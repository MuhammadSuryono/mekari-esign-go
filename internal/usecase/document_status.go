package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"go.uber.org/zap"

	"mekari-esign/internal/domain/entity"
	"mekari-esign/internal/infrastructure/httpclient"
	"mekari-esign/internal/infrastructure/redis"
)

const (
	stageSignedSaved    = "signed_saved"
	stageStampRequested = "stamp_requested"
	stageFinished       = "finished"

	statusLockKeyPrefix   = "mekari:lock:entry:"
	statusLockTTL         = 5 * time.Minute
	statusSyncConcurrency = 3

	// MaxStatusSyncBatch is the maximum number of NAV rows accepted in one status sync request.
	MaxStatusSyncBatch = 50
)

type documentStatusAction struct {
	SaveSigned   bool
	RequestStamp bool
	SaveFinish   bool
}

// documentStatusActionFor decides which file side effects still need to run.
// Mekari status is the trigger. stage is the guard that stops a repeated poll from doing the work again.
func documentStatusActionFor(stage, signingStatus, stampingStatus string, deferredStamp bool) documentStatusAction {
	if stage == stageFinished {
		return documentStatusAction{}
	}
	if stampingStatus == "success" {
		return documentStatusAction{SaveFinish: true}
	}
	if signingStatus != "completed" || stage == stageStampRequested {
		return documentStatusAction{}
	}

	action := documentStatusAction{}
	if stage == "" {
		action.SaveSigned = true
	}
	if deferredStamp {
		action.RequestStamp = true
	}
	return action
}

func saveDocumentMapping(ctx context.Context, redisClient *redis.RedisClient, mapping *DocumentMapping) error {
	if mapping.ActiveDocumentID == "" {
		mapping.ActiveDocumentID = mapping.DocumentID
	}

	raw, err := json.Marshal(mapping)
	if err != nil {
		return fmt.Errorf("failed to marshal document mapping: %w", err)
	}
	value := string(raw)

	if mapping.EntryNo != 0 {
		if err := redisClient.Set(ctx, entryNoKeyPrefix+strconv.Itoa(mapping.EntryNo), value, 0); err != nil {
			return fmt.Errorf("failed to save entry mapping: %w", err)
		}
	}
	if mapping.DocumentID != "" {
		if err := redisClient.Set(ctx, documentKeyPrefix+mapping.DocumentID, value, 0); err != nil {
			return fmt.Errorf("failed to save document mapping: %w", err)
		}
	}
	if mapping.ActiveDocumentID != "" && mapping.ActiveDocumentID != mapping.DocumentID {
		if err := redisClient.Set(ctx, documentKeyPrefix+mapping.ActiveDocumentID, value, 0); err != nil {
			return fmt.Errorf("failed to save active document mapping: %w", err)
		}
	}
	return nil
}

func (u *webhookUsecase) ProcessDocumentStatus(ctx context.Context, entryNo int) error {
	mapping, err := u.loadMappingByEntry(ctx, entryNo)
	if err != nil {
		return err
	}

	activeID := mapping.ActiveDocumentID
	if activeID == "" {
		activeID = mapping.DocumentID
	}
	if activeID == "" {
		return fmt.Errorf("document id missing for entry %d", entryNo)
	}

	var payload entity.WebhookPayload
	reqCtx := &httpclient.RequestContext{
		Email:     mapping.Email,
		InvoiceNo: mapping.InvoiceNumber,
		EntryNo:   mapping.EntryNo,
	}
	if err := u.localClient.Get(ctx, reqCtx, "/documents/"+activeID, &payload); err != nil {
		return fmt.Errorf("failed to get document detail: %w", err)
	}
	if payload.Data.ID == "" {
		payload.Data.ID = activeID
	}

	u.logger.Info("Processing document status",
		zap.Int("entry_no", entryNo),
		zap.String("document_id", activeID),
		zap.String("signing_status", payload.Data.Attributes.SigningStatus),
		zap.String("stamping_status", payload.Data.Attributes.StampingStatus),
		zap.String("stage", mapping.Stage),
	)

	return u.applyDocumentStatus(ctx, mapping, &payload)
}

func (u *webhookUsecase) loadMappingByEntry(ctx context.Context, entryNo int) (*DocumentMapping, error) {
	data, err := u.redisClient.Get(ctx, entryNoKeyPrefix+strconv.Itoa(entryNo))
	if err != nil || data == "" {
		return nil, fmt.Errorf("document mapping not found for entry %d", entryNo)
	}

	var mapping DocumentMapping
	if err := json.Unmarshal([]byte(data), &mapping); err != nil {
		return nil, fmt.Errorf("failed to parse document mapping: %w", err)
	}
	if mapping.EntryNo == 0 {
		mapping.EntryNo = entryNo
	}
	return &mapping, nil
}

func (u *webhookUsecase) applyDocumentStatus(ctx context.Context, mapping *DocumentMapping, payload *entity.WebhookPayload) error {
	documentID := payload.Data.ID
	if mapping.InvoiceNumber == "" {
		mapping.InvoiceNumber = extractInvoiceNumber(payload.Data.Attributes.Filename)
	}

	docInfo := &entity.DocumentInfo{
		DocumentID:     documentID,
		Email:          mapping.Email,
		InvoiceNumber:  mapping.InvoiceNumber,
		Filename:       payload.Data.Attributes.Filename,
		SigningStatus:  payload.Data.Attributes.SigningStatus,
		StampingStatus: payload.Data.Attributes.StampingStatus,
		DocURL:         payload.Data.Attributes.DocURL,
		UpdatedAt:      time.Now(),
	}
	docInfoJSON, err := json.Marshal(docInfo)
	if err != nil {
		return fmt.Errorf("failed to marshal document info: %w", err)
	}
	docInfoKey := documentInfoKeyPrefix + documentID
	if err := u.redisClient.Set(ctx, docInfoKey, string(docInfoJSON), 0); err != nil {
		return fmt.Errorf("failed to save document info: %w", err)
	}

	if err := u.sendNAVLogEntry(ctx, payload, mapping); err != nil {
		u.logger.Warn("Failed to send log entry to NAV",
			zap.String("document_id", documentID),
			zap.Int("entry_no", mapping.EntryNo),
			zap.Error(err),
		)
	}

	lockKey := statusLockKeyPrefix + strconv.Itoa(mapping.EntryNo)
	locked, err := u.redisClient.SetNX(ctx, lockKey, "1", statusLockTTL)
	if err != nil {
		return fmt.Errorf("failed to acquire status lock: %w", err)
	}
	if !locked {
		u.logger.Info("Status sync already in progress, skipped file actions",
			zap.Int("entry_no", mapping.EntryNo),
			zap.String("document_id", documentID),
		)
		return nil
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := u.redisClient.Del(unlockCtx, lockKey); err != nil {
			u.logger.Warn("Failed to release status lock",
				zap.Int("entry_no", mapping.EntryNo),
				zap.Error(err),
			)
		}
	}()

	if fresh, err := u.loadMappingByEntry(ctx, mapping.EntryNo); err != nil {
		u.logger.Warn("Failed to reload document mapping after lock",
			zap.Int("entry_no", mapping.EntryNo),
			zap.Error(err),
		)
	} else {
		if fresh.InvoiceNumber == "" {
			fresh.InvoiceNumber = mapping.InvoiceNumber
		}
		if fresh.Email == "" {
			fresh.Email = mapping.Email
		}
		mapping = fresh
	}

	deferredStamp := !mapping.StampInline &&
		payload.Data.Attributes.StampingStatus == "none" &&
		mapping.StampPositions != nil &&
		mapping.Stamping
	action := documentStatusActionFor(
		mapping.Stage,
		payload.Data.Attributes.SigningStatus,
		payload.Data.Attributes.StampingStatus,
		deferredStamp,
	)
	if !action.SaveSigned && !action.RequestStamp && !action.SaveFinish {
		return nil
	}

	var progressPath, finishPath string
	navSetup, err := u.getNAVSetupCached(ctx, mapping.EntryNo)
	if err != nil {
		u.logger.Warn("Failed to get NAV setup, using config values", zap.Error(err))
	}
	if navSetup != nil {
		progressPath = navSetup.FileLocationProcess
		finishPath = navSetup.FileLocationIn
	}

	if action.SaveSigned || action.RequestStamp {
		if err := u.saveSignedDocument(ctx, mapping, payload, progressPath, action); err != nil {
			return err
		}
	}
	if action.SaveFinish {
		if err := u.saveFinishedDocument(ctx, mapping, payload, progressPath, finishPath); err != nil {
			return err
		}
	}
	return nil
}

func (u *webhookUsecase) saveSignedDocument(ctx context.Context, mapping *DocumentMapping, payload *entity.WebhookPayload, progressPath string, action documentStatusAction) error {
	documentID := payload.Data.ID
	u.logger.Info("Signing completed",
		zap.String("document_id", documentID),
		zap.String("stamping_status", payload.Data.Attributes.StampingStatus),
		zap.Bool("stamp_inline", mapping.StampInline),
		zap.Bool("save_signed", action.SaveSigned),
		zap.Bool("request_stamp", action.RequestStamp),
	)

	signedContent, err := u.DownloadDocument(ctx, mapping.Email, payload.Data.Attributes.DocURL)
	if err != nil {
		return fmt.Errorf("failed to download signed document: %w", err)
	}

	if action.SaveSigned {
		if err := u.replaceDocumentInProgress(mapping.InvoiceNumber, signedContent, progressPath); err != nil {
			u.logger.Error("Failed to replace document in progress",
				zap.String("document_id", documentID),
				zap.Error(err),
			)
		} else {
			mapping.Stage = stageSignedSaved
			if err := saveDocumentMapping(ctx, u.redisClient, mapping); err != nil {
				u.logger.Error("Failed to save signed_saved stage",
					zap.Int("entry_no", mapping.EntryNo),
					zap.Error(err),
				)
			}
		}
	}

	if action.RequestStamp {
		if err := u.RequestStamping(ctx, mapping.Email, signedContent, mapping); err != nil {
			u.logger.Error("Failed to request stamping",
				zap.String("document_id", documentID),
				zap.Error(err),
			)
		}
	}
	return nil
}

func (u *webhookUsecase) saveFinishedDocument(ctx context.Context, mapping *DocumentMapping, payload *entity.WebhookPayload, progressPath, finishPath string) error {
	documentID := payload.Data.ID
	u.logger.Info("Stamping completed, downloading final document",
		zap.String("document_id", documentID),
		zap.Int("entry_no", mapping.EntryNo),
	)

	originalFilename := mapping.Filename
	if originalFilename == "" {
		originalFilename = payload.Data.Attributes.Filename
	}

	finalContent, err := u.DownloadDocument(ctx, mapping.Email, payload.Data.Attributes.DocURL)
	if err != nil {
		return fmt.Errorf("failed to download final document: %w", err)
	}

	if finishPath != "" && progressPath != "" {
		err = u.docService.SaveToFinishAndDeleteProgressWithPath(originalFilename, finalContent, finishPath, progressPath)
	} else {
		err = u.docService.SaveToFinishAndDeleteProgress(originalFilename, finalContent)
	}
	if err != nil {
		return fmt.Errorf("failed to save final document: %w", err)
	}

	mapping.Stage = stageFinished
	if err := saveDocumentMapping(ctx, u.redisClient, mapping); err != nil {
		return fmt.Errorf("failed to save finished stage: %w", err)
	}

	if err := u.redisClient.Del(ctx, documentInfoKeyPrefix+documentID); err != nil {
		u.logger.Error("Failed to delete document info from Redis", zap.Error(err))
	}

	u.logger.Info("Stamped document saved to finish folder",
		zap.String("document_id", documentID),
		zap.String("filename", originalFilename),
		zap.String("finish_path", finishPath),
		zap.Int("size_bytes", len(finalContent)),
	)
	return nil
}

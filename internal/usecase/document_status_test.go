package usecase

import "testing"

func TestDocumentStatusActionFor(t *testing.T) {
	tests := []struct {
		name           string
		stage          string
		signingStatus  string
		stampingStatus string
		deferredStamp  bool
		want           documentStatusAction
	}{
		{
			name:           "pending sign does not touch files",
			signingStatus:  "in_progress",
			stampingStatus: "none",
			deferredStamp:  true,
		},
		{
			name:           "completed without stamp saves the signed file once",
			signingStatus:  "completed",
			stampingStatus: "none",
			want:           documentStatusAction{SaveSigned: true},
		},
		{
			name:           "completed deferred stamp saves and requests meterai",
			signingStatus:  "completed",
			stampingStatus: "none",
			deferredStamp:  true,
			want:           documentStatusAction{SaveSigned: true, RequestStamp: true},
		},
		{
			name:           "signed file already saved still requests deferred stamp",
			stage:          stageSignedSaved,
			signingStatus:  "completed",
			stampingStatus: "none",
			deferredStamp:  true,
			want:           documentStatusAction{RequestStamp: true},
		},
		{
			name:           "stamp already requested does not repeat",
			stage:          stageStampRequested,
			signingStatus:  "completed",
			stampingStatus: "none",
			deferredStamp:  true,
		},
		{
			name:           "inline stamp waits without a second stamp request",
			stage:          stageSignedSaved,
			signingStatus:  "completed",
			stampingStatus: "pending",
		},
		{
			name:           "stamping success moves the file to finish",
			stage:          stageStampRequested,
			signingStatus:  "completed",
			stampingStatus: "success",
			want:           documentStatusAction{SaveFinish: true},
		},
		{
			name:           "finished stage skips file work",
			stage:          stageFinished,
			signingStatus:  "completed",
			stampingStatus: "success",
		},
		{
			name:           "voided document does not touch files",
			signingStatus:  "voided",
			stampingStatus: "none",
			deferredStamp:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := documentStatusActionFor(tt.stage, tt.signingStatus, tt.stampingStatus, tt.deferredStamp)
			if got != tt.want {
				t.Fatalf("action = %+v, want %+v", got, tt.want)
			}
		})
	}
}

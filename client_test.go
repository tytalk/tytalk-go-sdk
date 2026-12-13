package tytalksdk

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestWebhookSignAndVerify(t *testing.T) {
	body := []byte(`{"event":"room.closed","room_id":"rm-1"}`)
	now := time.Now()
	sig := SignWebhookPayload("whsec_go", body, now)
	if !VerifyWebhookSignature("whsec_go", sig, body, 5*time.Minute) {
		t.Fatal("expected valid signature")
	}
	if VerifyWebhookSignature("wrong", sig, body, 5*time.Minute) {
		t.Fatal("expected mismatch for wrong secret")
	}
	staleSig := SignWebhookPayload("whsec_go", body, now.Add(-10*time.Minute))
	if VerifyWebhookSignature("whsec_go", staleSig, body, 5*time.Minute) {
		t.Fatal("expected stale signature to be rejected")
	}
}

func TestClientRoomAndRecordingFlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-App-Id") != "app-1" || r.Header.Get("X-App-Secret") != "sec-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sdk/rooms":
			_ = json.NewEncoder(w).Encode(map[string]any{"room": Room{ID: "rm-7", RoomName: "studio"}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sdk/rooms/rm-7/token":
			_ = json.NewEncoder(w).Encode(MintTokenResponse{RoomToken: "tok-7", UID: "alice", Role: "speaker"})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sdk/rooms/rm-7/recordings/start":
			_ = json.NewEncoder(w).Encode(map[string]any{"recording": Recording{ID: "rec-7", Status: "recording"}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sdk/rooms/rm-7/recordings/stop":
			_ = json.NewEncoder(w).Encode(map[string]any{"recording": Recording{ID: "rec-7", Status: "ready", Packets: 30}})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sdk/recordings":
			_ = json.NewEncoder(w).Encode(map[string]any{"recordings": []Recording{{ID: "rec-7", Status: "ready"}}})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/recordings/rec-7/download":
			_, _ = w.Write([]byte("OggS-slot1"))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/sdk/recordings/rec-7":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "deleted": "rec-7"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "app-1", "sec-1")
	ctx := context.Background()

	rm, err := c.CreateRoom(ctx, CreateRoomRequest{RoomName: "studio", SlotCount: 8, GetOrCreate: true})
	if err != nil || rm.ID != "rm-7" {
		t.Fatalf("CreateRoom failed: %+v %v", rm, err)
	}
	tok, err := c.MintToken(ctx, rm.ID, MintTokenRequest{UID: "alice", Role: "speaker"})
	if err != nil || tok.RoomToken != "tok-7" {
		t.Fatalf("MintToken failed: %+v %v", tok, err)
	}
	rec, err := c.StartRecording(ctx, rm.ID)
	if err != nil || rec.ID != "rec-7" {
		t.Fatalf("StartRecording failed: %+v %v", rec, err)
	}
	fin, err := c.StopRecording(ctx, rm.ID)
	if err != nil || fin.Packets != 30 {
		t.Fatalf("StopRecording failed: %+v %v", fin, err)
	}
	list, err := c.ListRecordings(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListRecordings failed: %+v %v", list, err)
	}
	slot := 1
	raw, err := c.DownloadRecording(ctx, rec.ID, &slot)
	if err != nil || !bytes.Equal(raw, []byte("OggS-slot1")) {
		t.Fatalf("DownloadRecording failed: %q %v", string(raw), err)
	}
	if err := c.DeleteRecording(ctx, rec.ID); err != nil {
		t.Fatalf("DeleteRecording failed: %v", err)
	}
}

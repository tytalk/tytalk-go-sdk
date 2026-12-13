package tytalksdk

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("tytalksdk: HTTP %d: %s", e.StatusCode, e.Message)
}

type Client struct {
	baseURL   string
	appID     string
	appSecret string
	hc        *http.Client
}

type Option func(*Client)

func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.hc = hc
		}
	}
}

func NewClient(baseURL, appID, appSecret string, opts ...Option) *Client {
	c := &Client{
		baseURL:   strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		appID:     appID,
		appSecret: appSecret,
		hc:        &http.Client{Timeout: 20 * time.Second},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

type Room struct {
	ID              string `json:"id"`
	TenantID        string `json:"tenant_id"`
	AppID           string `json:"app_id"`
	NS              string `json:"ns"`
	RoomName        string `json:"room_name"`
	Profile         string `json:"profile"`
	SlotCount       int    `json:"slot_count"`
	RoomEpoch       uint64 `json:"room_epoch"`
	Status          string `json:"status"`
	VoiceBitrateBps int    `json:"voice_bitrate_bps,omitempty"`
	MusicBitrateBps int    `json:"music_bitrate_bps,omitempty"`
	PublishPolicy   string `json:"publish_policy,omitempty"`
}

type CreateRoomRequest struct {
	RoomName         string `json:"room_name"`
	Profile          string `json:"profile,omitempty"`
	SlotCount        int    `json:"slot_count,omitempty"`
	GetOrCreate      bool   `json:"get_or_create,omitempty"`
	VoiceBitrateBps  int    `json:"voice_bitrate_bps,omitempty"`
	MusicBitrateBps  int    `json:"music_bitrate_bps,omitempty"`
	PublishPolicy    string `json:"publish_policy,omitempty"`
	RequireSeatGrant *bool  `json:"require_seat_grant,omitempty"`
}

type PublishGrant struct {
	UID       string   `json:"uid"`
	Sources   []string `json:"sources"`
	GrantedAt int64    `json:"granted_at"`
	ExpiresAt int64    `json:"expires_at,omitempty"`
}

type SpeakerGrantSpec struct {
	UID     string   `json:"uid"`
	Sources []string `json:"sources,omitempty"`
	TTLSec  int      `json:"ttl_sec,omitempty"`
}

type MintTokenRequest struct {
	UID    string `json:"uid"`
	Role   string `json:"role,omitempty"`
	TTLSec int    `json:"ttl_sec,omitempty"`
}

type MintTokenResponse struct {
	RoomToken  string `json:"room_token"`
	UID        string `json:"uid"`
	Role       string `json:"role"`
	ExpiresAt  int64  `json:"expires_at"`
	Room       Room   `json:"room"`
	ICEServers []any  `json:"ice_servers"`
}

type RecordingTrack struct {
	Slot          int    `json:"slot"`
	UID           string `json:"uid"`
	File          string `json:"file"`
	StartOffsetMs int64  `json:"start_offset_ms,omitempty"`
	Packets       uint64 `json:"packets"`
	SizeBytes     int64  `json:"size_bytes"`
}

type Recording struct {
	ID         string           `json:"id"`
	RoomID     string           `json:"room_id"`
	RoomName   string           `json:"room_name"`
	NodeID     string           `json:"node_id"`
	Status     string           `json:"status"`
	FileName   string           `json:"file_name"`
	StorageKey string           `json:"storage_key,omitempty"`
	MixMode    string           `json:"mix_mode,omitempty"`
	Waveform   []int            `json:"waveform,omitempty"`
	DurationMs int64            `json:"duration_ms"`
	SizeBytes  int64            `json:"size_bytes"`
	Packets    int64            `json:"packets"`
	Tracks     []RecordingTrack `json:"tracks,omitempty"`
}

func (c *Client) doJSON(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("X-App-Id", c.appID)
	req.Header.Set("X-App-Secret", c.appSecret)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errBody struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &errBody)
		msg := errBody.Error
		if msg == "" {
			msg = strings.TrimSpace(string(raw))
		}
		return &APIError{StatusCode: resp.StatusCode, Message: msg}
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func (c *Client) CreateRoom(ctx context.Context, req CreateRoomRequest) (Room, error) {
	var wrap struct {
		Room Room `json:"room"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/sdk/rooms", req, &wrap)
	return wrap.Room, err
}

func (c *Client) MintToken(ctx context.Context, roomID string, req MintTokenRequest) (MintTokenResponse, error) {
	var out MintTokenResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/sdk/rooms/"+url.PathEscape(roomID)+"/token", req, &out)
	return out, err
}

func (c *Client) GrantSlot(ctx context.Context, roomID, uid string, slot *int, force bool) error {
	body := map[string]any{"uid": uid, "force": force}
	if slot != nil {
		body["slot"] = *slot
	}
	return c.doJSON(ctx, http.MethodPost, "/api/v1/sdk/rooms/"+url.PathEscape(roomID)+"/slots/grant", body, nil)
}

func (c *Client) RevokeSlot(ctx context.Context, roomID, uid string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/sdk/rooms/"+url.PathEscape(roomID)+"/slots/revoke", map[string]any{"uid": uid}, nil)
}

func (c *Client) AllowSpeaker(ctx context.Context, roomID, uid string, sources []string, ttlSec int) (PublishGrant, error) {
	body := map[string]any{"uid": uid}
	if len(sources) > 0 {
		body["sources"] = sources
	}
	if ttlSec > 0 {
		body["ttl_sec"] = ttlSec
	}
	var wrap struct {
		Grant PublishGrant `json:"grant"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/sdk/rooms/"+url.PathEscape(roomID)+"/speakers/allow", body, &wrap)
	return wrap.Grant, err
}

func (c *Client) RevokeSpeaker(ctx context.Context, roomID, uid, reason string) (int, error) {
	body := map[string]any{"uid": uid}
	if reason != "" {
		body["reason"] = reason
	}
	var wrap struct {
		RevokedSlots int `json:"revoked_slots"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/sdk/rooms/"+url.PathEscape(roomID)+"/speakers/revoke", body, &wrap)
	return wrap.RevokedSlots, err
}

func (c *Client) SyncSpeakers(ctx context.Context, roomID string, speakers []SpeakerGrantSpec, reason string) ([]PublishGrant, []string, error) {
	body := map[string]any{"speakers": speakers}
	if reason != "" {
		body["reason"] = reason
	}
	var wrap struct {
		Speakers    []PublishGrant `json:"speakers"`
		RevokedUIDs []string       `json:"revoked_uids"`
	}
	err := c.doJSON(ctx, http.MethodPut, "/api/v1/sdk/rooms/"+url.PathEscape(roomID)+"/speakers", body, &wrap)
	return wrap.Speakers, wrap.RevokedUIDs, err
}

func (c *Client) ListSpeakers(ctx context.Context, roomID string) ([]PublishGrant, string, error) {
	var wrap struct {
		PublishPolicy string         `json:"publish_policy"`
		Speakers      []PublishGrant `json:"speakers"`
	}
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/sdk/rooms/"+url.PathEscape(roomID)+"/speakers", nil, &wrap)
	return wrap.Speakers, wrap.PublishPolicy, err
}

func (c *Client) KickUser(ctx context.Context, roomID, uid, reason string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/sdk/rooms/"+url.PathEscape(roomID)+"/kick", map[string]any{"uid": uid, "reason": reason}, nil)
}

func (c *Client) CloseRoom(ctx context.Context, roomID string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/sdk/rooms/"+url.PathEscape(roomID)+"/close", map[string]any{}, nil)
}

func (c *Client) StartRecording(ctx context.Context, roomID string) (Recording, error) {
	var wrap struct {
		Recording Recording `json:"recording"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/sdk/rooms/"+url.PathEscape(roomID)+"/recordings/start", map[string]any{}, &wrap)
	return wrap.Recording, err
}

func (c *Client) StopRecording(ctx context.Context, roomID string) (Recording, error) {
	var wrap struct {
		Recording Recording `json:"recording"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/sdk/rooms/"+url.PathEscape(roomID)+"/recordings/stop", map[string]any{}, &wrap)
	return wrap.Recording, err
}

func (c *Client) ListRecordings(ctx context.Context) ([]Recording, error) {
	var wrap struct {
		Recordings []Recording `json:"recordings"`
	}
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/sdk/recordings", nil, &wrap)
	return wrap.Recordings, err
}

func (c *Client) DownloadRecording(ctx context.Context, recordingID string, slot *int) ([]byte, error) {
	return c.DownloadRecordingFormat(ctx, recordingID, slot, "ogg")
}

func (c *Client) DownloadRecordingFormat(ctx context.Context, recordingID string, slot *int, format string) ([]byte, error) {
	u := c.baseURL + "/api/v1/recordings/" + url.PathEscape(recordingID) + "/download?dl=1"
	if slot != nil {
		u += fmt.Sprintf("&slot=%d", *slot)
	}
	if format == "wav" || format == "ogg" {
		u += "&format=" + format
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-App-Id", c.appID)
	req.Header.Set("X-App-Secret", c.appSecret)
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &APIError{StatusCode: resp.StatusCode, Message: strings.TrimSpace(string(data))}
	}
	return data, nil
}

func (c *Client) DeleteRecording(ctx context.Context, recordingID string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/v1/sdk/recordings/"+url.PathEscape(recordingID), nil, nil)
}

// SignWebhookPayload computes an X-Tytalk-Signature header ("t=<unix>,v1=<hex>").
func SignWebhookPayload(secret string, body []byte, now time.Time) string {
	ts := strconv.FormatInt(now.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts))
	mac.Write([]byte("."))
	mac.Write(body)
	return "t=" + ts + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

// VerifyWebhookSignature validates X-Tytalk-Signature with constant-time HMAC-SHA256
// and optional replay protection when maxSkew > 0.
func VerifyWebhookSignature(secret, sigHeader string, body []byte, maxSkew time.Duration) bool {
	if secret == "" || sigHeader == "" {
		return false
	}
	var tsStr, v1 string
	for _, part := range strings.Split(sigHeader, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "t":
			tsStr = kv[1]
		case "v1":
			v1 = kv[1]
		}
	}
	if tsStr == "" || v1 == "" {
		return false
	}
	ts, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil || ts <= 0 {
		return false
	}
	if maxSkew > 0 {
		diff := time.Since(time.Unix(ts, 0))
		if diff < 0 {
			diff = -diff
		}
		if diff > maxSkew {
			return false
		}
	}
	gotSig, err := hex.DecodeString(v1)
	if err != nil || len(gotSig) == 0 {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(tsStr))
	mac.Write([]byte("."))
	mac.Write(body)
	return hmac.Equal(gotSig, mac.Sum(nil))
}

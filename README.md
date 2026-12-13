# TyTalk Cloud Go Server SDK (`tytalksdk`)

Official zero-dependency Go server SDK for [TyTalk Cloud](https://tytalk.cc) — Multi-Region Elastic RTC PaaS (50% lower list price than Agora/TRTC, transparent 1:2:4:9 voice-equivalent pool, 10,000 free min/month).

## Installation

```bash
go get github.com/tytalk/tytalk-go-sdk@v1.2.1
```

## Quick Start

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	tytalksdk "github.com/tytalk/tytalk-go-sdk"
)

func main() {
	sdk := tytalksdk.NewClient(
		"https://api.tytalk.cc",
		os.Getenv("TYTALK_APP_ID"),
		os.Getenv("TYTALK_APP_SECRET"),
	)

	ctx := context.Background()
	rm, err := sdk.CreateRoom(ctx, tytalksdk.CreateRoomRequest{
		RoomName:    "team-standup-01",
		Profile:     "av_meeting", // or "voice_pool" for high-concurrency voice rooms
		SlotCount:   8,
		GetOrCreate: true,
	})
	if err != nil {
		log.Fatal(err)
	}

	tok, err := sdk.MintToken(ctx, rm.ID, tytalksdk.MintTokenRequest{
		UID:    "user_alice",
		Role:   "speaker", // listener | speaker | moderator
		TTLSec: 3600,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("RoomToken:", tok.RoomToken)
}
```

## Features
- Zero external dependencies (Go standard library only, Go 1.22+)
- Room creation (`av_meeting` & `voice_pool`), `grant_required` speaker gating, `SyncSpeakers` phase switching
- Cloud audio recording control & OGG/WAV download
- Constant-time HMAC-SHA256 webhook signature verification (`VerifyWebhookSignature`)

## Resources
- Live 10-Second Experience Room: https://console.tytalk.cc/demo
- Full Documentation & SDK Center: https://tytalk.cc/docs#sdk-center
- Support: contact@tytalk.cc

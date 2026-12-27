package main

// A login can be shared. Never report a provider name, channel, device ID
// or an inferred cause. A timing match is evidence, not attribution.
type relayReading struct {
	PacketMS *int64 `json:"packetMS"`
	Issue    string `json:"issue"`
	IssueSec int    `json:"issueSec"`
	Resumed  bool   `json:"resumed"`
}

func (r *playbackReport) compareRelay(status meshStatus) {
	r.Streams = &status.Streams
	if status.Streams == 0 {
		r.Note = "No active stream on this login."
		return
	}
	if status.Streams != 1 {
		r.Note = "Several streams use this login. Relay events cannot be assigned to this TV."
		return
	}
	s := status.relay
	if s == nil || s.PacketMS == nil || *s.PacketMS < -1 || s.IssueSec < 0 || s.IssueSec > 300 || !oneOf(s.Issue, "", "timeout", "gap", "connect", "ended", "interruption") {
		r.Note = "Relay timing unavailable for this stream."
		return
	}
	r.Relay = s
	switch {
	case *s.PacketMS < 0:
		r.Note = "The relay is waiting for its first packet."
	case *s.PacketMS >= 3000:
		r.Note = "No new relay packets for at least three seconds. The TV may still have buffered video."
	case s.Issue != "" && !s.Resumed:
		r.Note = "The relay reported an interruption. Waiting for new packets."
	case s.Issue != "" && r.EventAge != nil && *r.EventAge-s.IssueSec <= 15 && s.IssueSec-*r.EventAge <= 15:
		r.Note = "A TV error and relay interruption occurred within 15 seconds of each other. Packets have resumed."
	case s.Issue != "":
		r.Note = "Relay packets resumed after an interruption. No matching TV error was confirmed."
	case r.State == "No frame advance sampled":
		r.Note = "Relay packets are arriving. Check for a pause or menu before troubleshooting the TV."
	case r.EventAge != nil:
		r.Note = "A recent TV error was recorded. No matching interruption is visible on this relay session."
	case r.State == "Video advancing":
		r.Note = "Video is advancing and relay packets are arriving."
	default:
		r.Note = "Relay packets are arriving. Video movement was not confirmed."
	}
}

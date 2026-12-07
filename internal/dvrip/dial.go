// Package dvrip opens a DVRIP camera as an av/relay source.
//
// vdk av/relay fans one session out to many viewers. Its built-in dialer
// speaks RTSP only, so this package adapts the existing format/dvrip client
// to relay.Source: codecs, a packet channel and signals. The HTTP server
// writes those packets with webrtcv4.
package dvrip

import (
	"fmt"
	"log"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/deepch/vdk/av"
	"github.com/deepch/vdk/av/relay"
	vdkdvrip "github.com/deepch/vdk/format/dvrip"
)

// Dial connects to cfg.URL with the vdk DVRIP client and returns once the
// TCP session is up. Codecs arrive later, on SignalCodecUpdate, because the
// client learns SPS/PPS from the first frames.
func Dial(cfg relay.Config) (relay.Source, error) {
	noteIgnored(cfg)
	if err := checkURL(cfg.URL); err != nil {
		return nil, err
	}
	// DialTimeout and ReadWriteTimeout are set for a client that reads them.
	// vdk v0.0.32 uses its own 2s dial and 5s deadlines and ignores both.
	c, err := vdkdvrip.Dial(vdkdvrip.ClientOptions{
		URL:              cfg.URL,
		DisableAudio:     cfg.DisableAudio,
		Debug:            cfg.Debug,
		DialTimeout:      3 * time.Second,
		ReadWriteTimeout: 3 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("dvrip %s: %w", redact(cfg.URL), err)
	}
	s := &source{
		c:       c,
		packets: make(chan *av.Packet, 64),
		signals: make(chan int, 4),
		done:    make(chan struct{}),
		last:    map[int8]time.Duration{},
	}
	go s.loop()
	return s, nil
}

// noteIgnored warns once when a config asks for RTSP transport options the
// DVRIP client cannot apply.
func noteIgnored(cfg relay.Config) {
	if !cfg.UDP && !cfg.InsecureTLS {
		return
	}
	ignoreOnce.Do(func() {
		log.Print("dvrip: udp and insecure_tls do not apply; the vdk client uses TCP and has no TLS")
	})
}

var ignoreOnce sync.Once

func checkURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "dvrip") || u.Hostname() == "" {
		return fmt.Errorf("dvrip: want a dvrip://host[:port]/stream URL, got %s", redact(raw))
	}
	return nil
}

// redact hides the password of a DVRIP URL for logs and errors.
func redact(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return "dvrip URL"
	}
	return u.Redacted()
}

// source is one DVRIP session seen as a relay.Source.
type source struct {
	c       *vdkdvrip.Client
	mu      sync.Mutex
	codecs  []av.CodecData
	packets chan *av.Packet
	signals chan int
	done    chan struct{}
	once    sync.Once

	// last presentation time per track. format/dvrip sets Duration and
	// leaves Time at 0; webrtcv4 stamps RTP from Time, and equal times
	// share one video timestamp, so a live picture would never advance.
	last map[int8]time.Duration
}

func (s *source) loop() {
	for {
		select {
		case <-s.done:
			return
		case sig, ok := <-s.c.Signals:
			if !ok {
				s.signal(relay.SignalStop)
				return
			}
			// The client's constants are not the relay's: its codec-update
			// value equals relay.SignalStop. Translate before the hub sees it.
			if sig == vdkdvrip.SignalCodecUpdate {
				s.snapshotCodecs()
				s.signal(relay.SignalCodecUpdate)
				continue
			}
			s.signal(relay.SignalStop)
			return
		case pkt, ok := <-s.c.OutgoingPacketQueue:
			if !ok {
				s.signal(relay.SignalStop)
				return
			}
			if pkt == nil {
				continue
			}
			stamped := s.stamp(pkt)
			select {
			case s.packets <- &stamped:
			case <-s.done:
				return
			}
		}
	}
}

func (s *source) snapshotCodecs() {
	s.mu.Lock()
	s.codecs = slices.Clone(s.c.CodecData)
	s.mu.Unlock()
}

func (s *source) signal(sig int) {
	select {
	case s.signals <- sig:
	case <-s.done:
	}
}

// stamp copies pkt and gives it an increasing Time when the client did not.
// A source that already advances Time is left alone.
func (s *source) stamp(pkt *av.Packet) av.Packet {
	p := *pkt
	prev, ok := s.last[p.Idx]
	if !ok {
		s.last[p.Idx] = p.Time
		return p
	}
	if p.Time > prev {
		s.last[p.Idx] = p.Time
		return p
	}
	step := p.Duration
	if step <= 0 {
		step = 40 * time.Millisecond
		if p.Idx != 0 {
			step = 20 * time.Millisecond
		}
	}
	p.Time = prev + step
	s.last[p.Idx] = p.Time
	return p
}

func (s *source) Codecs() []av.CodecData {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.codecs)
}

func (s *source) Packets() <-chan *av.Packet { return s.packets }
func (s *source) Signals() <-chan int        { return s.signals }

// Close ends the session. The reader returns on done, and closing the TCP
// connection makes the client's monitor exit.
func (s *source) Close() {
	s.once.Do(func() {
		close(s.done)
		s.c.Close()
	})
}

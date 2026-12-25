package dvrip

import (
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/deepch/vdk/av"
	"github.com/deepch/vdk/av/relay"
	vdkdvrip "github.com/deepch/vdk/format/dvrip"
)

func TestCheckURL(t *testing.T) {
	for _, raw := range []string{"", "rtsp://cam/Main", "http://cam/Main", "dvrip:///Main", "://nope"} {
		if err := checkURL(raw); err == nil {
			t.Errorf("%q accepted", raw)
		}
	}
	if err := checkURL("dvrip://user:secret@192.168.1.10/Main"); err != nil {
		t.Fatal(err)
	}
	if err := checkURL("dvrip://192.168.1.10:34567/Extra"); err != nil {
		t.Fatal(err)
	}
}

func TestRedactHidesPassword(t *testing.T) {
	got := redact("dvrip://admin:s3cret@192.168.1.10/Main")
	if strings.Contains(got, "s3cret") || !strings.Contains(got, "192.168.1.10") {
		t.Fatalf("redact = %q", got)
	}
}

func TestDialRejectsOtherSchemes(t *testing.T) {
	_, err := Dial(relay.Config{URL: "rtsp://user:s3cret@127.0.0.1/stream"})
	if err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Fatalf("err = %v", err)
	}
}

func TestDialConnectionRefusedRedactsPassword(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	_, err = Dial(relay.Config{URL: "dvrip://user:s3cret@" + addr + "/Main"})
	if err == nil {
		t.Fatal("dial to a closed port succeeded")
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Fatalf("password leaked: %v", err)
	}
}

type changingClient struct{ reads int }

func (c *changingClient) Streams() ([]av.CodecData, error) {
	return make([]av.CodecData, c.reads+1), nil
}
func (c *changingClient) Close() error { return nil }
func (c *changingClient) ReadPacket() (av.Packet, error) {
	c.reads++
	switch c.reads {
	case 1:
		return av.Packet{}, vdkdvrip.ErrCodecDataChange
	case 2:
		return av.Packet{IsKeyFrame: true}, nil
	}
	return av.Packet{}, io.EOF
}
func TestCodecChangeAndEOF(t *testing.T) {
	s := &source{c: &changingClient{}, signals: make(chan int, 4), packets: make(chan *av.Packet, 1), done: make(chan struct{}), last: map[int8]time.Duration{}}
	defer s.Close()
	go s.loop()
	for _, want := range []int{relay.SignalCodecUpdate, relay.SignalCodecUpdate, relay.SignalStop} {
		select {
		case got := <-s.signals:
			if got != want {
				t.Fatalf("signal %d, want %d", got, want)
			}
		case <-time.After(time.Second):
			t.Fatal("missing signal")
		}
	}
	if len(s.Codecs()) != 2 || len(s.packets) != 1 || !(<-s.packets).IsKeyFrame {
		t.Fatal("missing replacement codecs or queued key frame")
	}
}

func TestStamp(t *testing.T) {
	var s source
	s.last = map[int8]time.Duration{}
	first := s.stamp(&av.Packet{Idx: 0, Duration: 40 * time.Millisecond})
	second := s.stamp(&av.Packet{Idx: 0, Duration: 40 * time.Millisecond})
	audio := s.stamp(&av.Packet{Idx: 1, Duration: 20 * time.Millisecond})
	audio2 := s.stamp(&av.Packet{Idx: 1, Duration: 20 * time.Millisecond})
	if first.Time != 0 || second.Time != 40*time.Millisecond {
		t.Fatalf("video times %v %v", first.Time, second.Time)
	}
	if audio.Time != 0 || audio2.Time != 20*time.Millisecond {
		t.Fatalf("audio times %v %v", audio.Time, audio2.Time)
	}

	// A source that already advances Time is not rewritten.
	var live source
	live.last = map[int8]time.Duration{}
	a := live.stamp(&av.Packet{Idx: 0, Time: 0, Duration: time.Millisecond})
	b := live.stamp(&av.Packet{Idx: 0, Time: 40 * time.Millisecond, Duration: time.Millisecond})
	if a.Time != 0 || b.Time != 40*time.Millisecond {
		t.Fatalf("source times rewritten: %v %v", a.Time, b.Time)
	}

	// Duration 0 still has to move, or every frame shares one RTP timestamp.
	var flat source
	flat.last = map[int8]time.Duration{}
	flat.stamp(&av.Packet{Idx: 0})
	stepped := flat.stamp(&av.Packet{Idx: 0})
	if stepped.Time != 40*time.Millisecond {
		t.Fatalf("zero duration video time = %v", stepped.Time)
	}
}

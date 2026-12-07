package dvrip

import (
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

func TestCodecSignalIsNotAStop(t *testing.T) {
	// format/dvrip numbers its signals from 0. relay numbers them from 1.
	// Passing the client's codec update through would stop the session.
	if vdkdvrip.SignalCodecUpdate == relay.SignalCodecUpdate {
		t.Fatal("signal values match; the adapter's translation is now redundant")
	}
	if vdkdvrip.SignalCodecUpdate != relay.SignalStop {
		t.Fatal("vdk signal values changed; re-check map in loop")
	}
	if vdkdvrip.SignalStreamStop == relay.SignalStop {
		t.Fatal("stream-stop already equals relay stop; translation assumptions changed")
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

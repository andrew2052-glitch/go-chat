package protocol

import (
	"errors"
	"slices"
	"testing"
)

func TestNegotiateVersion(t *testing.T) {
	for _, tc := range []struct {
		client, server []int
		want           int
	}{
		{[]int{3, 1, 2, 2}, []int{1, 2, 4}, 2},
		{[]int{1, 3, 2}, []int{3, 2, 1}, 3},
		{[]int{1, 3}, []int{2, 4}, 0},
		{nil, []int{1}, 0},
		{[]int{1}, nil, 0},
	} {
		got, ok := negotiateVersion(tc.client, tc.server)
		if got != tc.want || ok != (tc.want != 0) {
			t.Errorf("%v and %v: got (%d,%t), want %d", tc.client, tc.server, got, ok, tc.want)
		}
	}
}

func TestReplyToHello(t *testing.T) {
	for _, versions := range [][]int{{2, 1}, {2, 3}} {
		cmd, err := Hello.New("007", HelloPayload{SupportedVersions: versions})
		if err != nil {
			t.Fatal(err)
		}
		reply, err := ReplyToHello(cmd)
		if err != nil {
			t.Fatal(err)
		}
		data, err := Encode(reply)
		if err != nil {
			t.Fatal(err)
		}
		env, err := Decode(data)
		if err != nil || env.RequestID != "007" {
			t.Fatalf("reply %s: %v", data, err)
		}
		if slices.Contains(versions, 1) {
			p, err := Welcome.Decode(env)
			if err != nil || p.ProtocolVersion != 1 {
				t.Fatalf("welcome %s: %v", data, err)
			}
		} else {
			p, err := UnsupportedVersion.Decode(env)
			if err != nil || !slices.Equal(p.SupportedVersions, []int{1}) {
				t.Fatalf("unsupported %s: %v", data, err)
			}
		}
	}
}

func TestInvalidHello(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		code ValidationCode
	}{
		{`{}`, CodeRequired},
		{`{"supported_versions":[]}`, CodeRequired},
		{`{"supported_versions":[1,0]}`, CodeInvalidVersion},
		{`{"supported_versions":[-1]}`, CodeInvalidVersion},
	} {
		cmd := Envelope{Kind: KindCommand, Type: TypeHello, RequestID: "007", Payload: []byte(tc.raw)}
		_, err := ReplyToHello(cmd)
		var failure *ValidationError
		if !errors.As(err, &failure) || failure.Field != "supported_versions" || failure.Code != tc.code {
			t.Errorf("%s: %v", tc.raw, err)
		}
	}
}

func TestInvalidHandshakeReplies(t *testing.T) {
	for _, p := range []Payload{WelcomePayload{}, WelcomePayload{-1}, UnsupportedVersionPayload{Message: "error"}, UnsupportedVersionPayload{SupportedVersions: []int{1}}} {
		if p.Validate() == nil {
			t.Errorf("accepted %+v", p)
		}
	}
}

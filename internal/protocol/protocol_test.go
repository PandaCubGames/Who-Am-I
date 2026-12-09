// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package protocol

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestEncodeDecodeRoundTrip(t *testing.T) {
	in := Message{
		V:    ProtocolVersion,
		Type: "hello",
		Data: json.RawMessage(`{"protocol":1}`),
	}
	raw, err := Encode(in)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	out, err := Decode(raw)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if out.V != in.V || out.Type != in.Type || string(out.Data) != string(in.Data) {
		t.Fatalf("round trip changed the message: in %+v, out %+v", in, out)
	}
}

func TestEncodeWritesEmptyDataObject(t *testing.T) {
	raw, err := Encode(Message{V: ProtocolVersion, Type: "hello"})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("encoded message is not JSON: %v", err)
	}
	if string(fields["data"]) != "{}" {
		t.Fatalf("data = %s, want {}", fields["data"])
	}
}

func TestDecodeRejections(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		code ErrorCode
	}{
		{"not JSON", `who am I?`, CodeBadMessage},
		{"JSON but not an object", `[1,2,3]`, CodeBadMessage},
		{"missing type", `{"v":1,"data":{}}`, CodeBadMessage},
		{"empty type", `{"v":1,"type":"","data":{}}`, CodeBadMessage},
		{"data not an object", `{"v":1,"type":"x","data":[1]}`, CodeBadMessage},
		{"version zero", `{"type":"x","data":{}}`, CodeUnsupportedProtocol},
		{"future version", `{"v":2,"type":"x","data":{}}`, CodeUnsupportedProtocol},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Decode([]byte(tc.raw))
			if err == nil {
				t.Fatalf("Decode(%q) accepted an invalid message", tc.raw)
			}
			var de *DecodeError
			if !errors.As(err, &de) {
				t.Fatalf("Decode(%q) returned %T, want *DecodeError", tc.raw, err)
			}
			if de.Code != tc.code {
				t.Fatalf("Decode(%q) code = %s, want %s", tc.raw, de.Code, tc.code)
			}
		})
	}
}

func TestDecodeAcceptsMissingData(t *testing.T) {
	m, err := Decode([]byte(`{"v":1,"type":"x"}`))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if string(m.Data) != "{}" {
		t.Fatalf("missing data decoded as %s, want {}", m.Data)
	}
}

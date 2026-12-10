// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package protocol

import (
	"encoding/json"
	"testing"
)

// decodeFields unmarshals an encoded message into raw JSON fields so the
// tests can assert the exact wire names.
func decodeFields(t *testing.T, m Message) (envelope map[string]json.RawMessage, data map[string]json.RawMessage) {
	t.Helper()
	raw, err := Encode(m)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("encoded message is not a JSON object: %v", err)
	}
	if err := json.Unmarshal(envelope["data"], &data); err != nil {
		t.Fatalf("data is not a JSON object: %v", err)
	}
	return envelope, data
}

func TestNewHello(t *testing.T) {
	envelope, data := decodeFields(t, NewHello("0.1.0"))
	if string(envelope["v"]) != "1" {
		t.Errorf(`v = %s, want 1`, envelope["v"])
	}
	if string(envelope["type"]) != `"hello"` {
		t.Errorf(`type = %s, want "hello"`, envelope["type"])
	}
	if string(data["protocol"]) != "1" {
		t.Errorf(`data.protocol = %s, want 1`, data["protocol"])
	}
	if string(data["server"]) != `"0.1.0"` {
		t.Errorf(`data.server = %s, want "0.1.0"`, data["server"])
	}
}

func TestNewError(t *testing.T) {
	envelope, data := decodeFields(t, NewError(CodeUnknownType, "no such type"))
	if string(envelope["v"]) != "1" {
		t.Errorf(`v = %s, want 1`, envelope["v"])
	}
	if string(envelope["type"]) != `"error"` {
		t.Errorf(`type = %s, want "error"`, envelope["type"])
	}
	if string(data["code"]) != `"unknown_type"` {
		t.Errorf(`data.code = %s, want "unknown_type"`, data["code"])
	}
	if string(data["message"]) != `"no such type"` {
		t.Errorf(`data.message = %s, want "no such type"`, data["message"])
	}
}

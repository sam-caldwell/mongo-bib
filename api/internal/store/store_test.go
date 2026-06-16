package store

import (
	"context"
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// These paths return before any *mongo.Database access, so a zero-value Store
// (nil db) is enough to exercise the validation/hex-parse error branches.
func TestStoreEarlyReturnErrors(t *testing.T) {
	s := &Store{}
	ctx := context.Background()

	if _, _, err := s.CreateEntry(ctx, nil); err == nil {
		t.Fatal("CreateEntry(nil) should error")
	}
	if _, _, err := s.CreateEntry(ctx, map[string]any{"journal_id": "not-hex"}); err == nil {
		t.Fatal("CreateEntry with bad FK hex should error")
	}
	if _, err := s.UpdateEntry(ctx, "id", nil); err == nil {
		t.Fatal("UpdateEntry(nil data) should error")
	}
	if _, err := s.UpdateEntry(ctx, "id", map[string]any{"journal_id": "not-hex"}); err == nil {
		t.Fatal("UpdateEntry with bad FK hex should error")
	}
	if err := s.DeleteEntry(ctx, "bad-hex"); err == nil {
		t.Fatal("DeleteEntry(bad hex) should error")
	}
	if _, err := s.GetEntry(ctx, "bad-hex"); err == nil {
		t.Fatal("GetEntry(bad hex) should error")
	}
}

func TestConvertObjectIDFields(t *testing.T) {
	validHex := "65f0a0a0a0a0a0a0a0a0a0a0"

	cases := []struct {
		name    string
		doc     map[string]any
		fields  []string
		wantErr bool
		check   func(*testing.T, map[string]any)
	}{
		{
			name:   "no fields list",
			doc:    map[string]any{"x": 1},
			fields: nil,
			check:  func(t *testing.T, d map[string]any) {},
		},
		{
			name:   "missing field is no-op",
			doc:    map[string]any{"other": "thing"},
			fields: []string{"absent"},
			check: func(t *testing.T, d map[string]any) {
				if _, ok := d["absent"]; ok {
					t.Fatalf("missing field should not be added")
				}
			},
		},
		{
			name:   "nil value is no-op",
			doc:    map[string]any{"k": nil},
			fields: []string{"k"},
			check: func(t *testing.T, d map[string]any) {
				if d["k"] != nil {
					t.Fatalf("nil should pass through, got %v", d["k"])
				}
			},
		},
		{
			name:   "non-string value passes through",
			doc:    map[string]any{"k": 42},
			fields: []string{"k"},
			check: func(t *testing.T, d map[string]any) {
				if d["k"] != 42 {
					t.Fatalf("non-string should pass through, got %v", d["k"])
				}
			},
		},
		{
			name:   "valid hex converts to ObjectID",
			doc:    map[string]any{"k": validHex},
			fields: []string{"k"},
			check: func(t *testing.T, d map[string]any) {
				oid, ok := d["k"].(bson.ObjectID)
				if !ok {
					t.Fatalf("want bson.ObjectID, got %T", d["k"])
				}
				if oid.Hex() != validHex {
					t.Fatalf("oid hex mismatch: %s", oid.Hex())
				}
			},
		},
		{
			name:    "invalid hex errors",
			doc:     map[string]any{"k": "not-hex"},
			fields:  []string{"k"},
			wantErr: true,
		},
		{
			name:   "empty fields slice no-op",
			doc:    map[string]any{"k": validHex},
			fields: []string{},
			check: func(t *testing.T, d map[string]any) {
				if _, ok := d["k"].(string); !ok {
					t.Fatalf("field should remain string when not in convert list")
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := convertObjectIDFields(tc.doc, tc.fields)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if tc.check != nil {
				tc.check(t, tc.doc)
			}
		})
	}
}

func TestFilterAllowed(t *testing.T) {
	d := map[string]any{"keep": 1, "drop": 2, "also_keep": 3}
	filterAllowed(d, map[string]bool{"keep": true, "also_keep": true})
	if _, ok := d["drop"]; ok {
		t.Fatalf("drop should have been filtered out")
	}
	if d["keep"] != 1 || d["also_keep"] != 3 {
		t.Fatalf("kept keys mangled: %+v", d)
	}
}

func TestIsDuplicateKey(t *testing.T) {
	if IsDuplicateKey(nil) {
		t.Fatalf("nil should not be duplicate key")
	}
	if IsDuplicateKey(errors.New("random")) {
		t.Fatalf("random error should not be duplicate key")
	}
	we := mongo.WriteException{
		WriteErrors: []mongo.WriteError{{Code: 11000, Message: "E11000 duplicate key"}},
	}
	if !IsDuplicateKey(we) {
		t.Fatalf("E11000 WriteException should be duplicate key")
	}
}

func TestErrNotFoundIsExported(t *testing.T) {
	if ErrNotFound == nil {
		t.Fatalf("ErrNotFound nil")
	}
	if !errors.Is(ErrNotFound, ErrNotFound) {
		t.Fatalf("errors.Is self-match failed")
	}
}

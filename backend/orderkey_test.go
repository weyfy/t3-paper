package main

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// testdata/orderkey.json: expected values made by running T3's own threadSort-*.js (0.0.42) in node.
func TestOrderKeysMatchT3(t *testing.T) {
	b, err := os.ReadFile("testdata/orderkey.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Between [][3]*string `json:"between"`
		Assign  []struct {
			OrderedIDs []string          `json:"orderedIds"`
			Keys       map[string]string `json:"keys"`
			MovedID    string            `json:"movedId"`
			Want       []struct {
				ID       string `json:"id"`
				OrderKey string `json:"orderKey"`
			} `json:"want"`
		} `json:"assign"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	for _, c := range v.Between {
		got, ok := keyBetween(*c[0], *c[1])
		if (c[2] == nil) == ok || ok && got != *c[2] {
			t.Errorf("between(%q, %q) = %q %v, T3 says %v", *c[0], *c[1], got, ok, c[2])
		}
	}
	for _, c := range v.Assign {
		var want []keyAssignment
		for _, w := range c.Want {
			want = append(want, keyAssignment{w.ID, w.OrderKey})
		}
		if got := assignKeys(c.OrderedIDs, c.Keys, c.MovedID); !reflect.DeepEqual(got, want) {
			t.Errorf("assign %v moved %s: got %v, T3 says %v", c.OrderedIDs, c.MovedID, got, want)
		}
	}
}

func TestSpreadKeysOrdered(t *testing.T) {
	ks := spreadKeys(100)
	for i := 1; i < len(ks); i++ {
		if ks[i-1] >= ks[i] || !validKey(ks[i]) {
			t.Fatalf("%v", ks)
		}
	}
}

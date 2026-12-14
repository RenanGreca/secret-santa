package main

import "testing"

func TestParsePlayerNames(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int
		wantErr bool
	}{
		{name: "trims names and ignores blank lines", input: "  Alice  \n\nBob\r\n", want: 2},
		{name: "requires two players", input: "Alice", wantErr: true},
		{name: "rejects duplicate names", input: "Alice\nalice", wantErr: true},
		{name: "rejects colliding slugs", input: "A B\nA-B", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			players, err := parsePlayerNames(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parsePlayerNames() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && len(players) != tt.want {
				t.Fatalf("got %d players, want %d", len(players), tt.want)
			}
		})
	}
}

func TestValidCreationKey(t *testing.T) {
	tests := []struct {
		name         string
		configured   string
		provided     string
		wantAccepted bool
	}{
		{name: "matching key", configured: "secret", provided: "secret", wantAccepted: true},
		{name: "wrong key", configured: "secret", provided: "wrong"},
		{name: "key must be configured", provided: "secret"},
		{name: "empty submitted key", configured: "secret"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validCreationKey(tt.configured, tt.provided); got != tt.wantAccepted {
				t.Errorf("validCreationKey() = %v, want %v", got, tt.wantAccepted)
			}
		})
	}
}

func TestCreateAssignments(t *testing.T) {
	players := []string{"Alice", "Bob", "Charlie"}
	assignments, err := createAssignments(players)
	if err != nil {
		t.Fatal(err)
	}
	if len(assignments) != len(players) {
		t.Fatalf("got %d assignments, want %d", len(assignments), len(players))
	}

	assignedFriends := make(map[string]bool)
	for _, player := range assignments {
		if player["name"] == player["friend"] {
			t.Errorf("%s was assigned to themself", player["name"])
		}
		if player["token"] == "" {
			t.Errorf("%s has an empty token", player["name"])
		}
		assignedFriends[player["friend"]] = true
	}
	if len(assignedFriends) != len(players) {
		t.Errorf("got %d unique recipients, want %d", len(assignedFriends), len(players))
	}
}

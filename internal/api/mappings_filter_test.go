package api

import "testing"

func TestSessionInfoIsUser(t *testing.T) {
	s := &SessionInfo{Subject: "sub-123", Email: "Jane.Doe@example.com", FullName: "Jane Doe", Username: "jdoe"}
	cases := map[string]bool{
		"Jane Doe":              true,
		"jane doe":              true,
		"jane.doe@example.com":  true,
		"JDOE":                  true,
		"sub-123":               true,
		" jane.doe@example.com": true,
		"someone@example.com":   false,
		"Jane Do":               false,
		"":                      false,
	}
	for in, want := range cases {
		if got := s.IsUser(in); got != want {
			t.Errorf("IsUser(%q) = %v, want %v", in, got, want)
		}
	}
	accented := &SessionInfo{FullName: "Zoë Åström"}
	if !accented.IsUser("zoë åström") {
		t.Error("case-insensitive match must handle non-ASCII letters")
	}
	var nilSession *SessionInfo
	if nilSession.IsUser("jdoe") {
		t.Error("nil session must not match anyone")
	}
}

func TestFilterMappings(t *testing.T) {
	user := &SessionInfo{FullName: "Jane Doe"}
	mappings := []DeploymentMapping{
		{ProjectID: "svc-b", EnvironmentID: "test-1", Branch: "feature-x", UpdatedBy: "Jane Doe"},
		{ProjectID: "svc-a", EnvironmentID: "test-1", Branch: "release", UpdatedBy: "Jane Doe"},
		{ProjectID: "svc-a", EnvironmentID: "test-2", Branch: "feature-y", UpdatedBy: "Jane Doe"},
		{ProjectID: "svc-a", EnvironmentID: "test-3", Branch: "feature-z", UpdatedBy: "Other Person"},
		{ProjectID: "svc-a", EnvironmentID: "test-4", Branch: "Release", UpdatedBy: "Jane Doe"},
	}

	got := FilterMappings(mappings, user, DefaultIgnoredBranches)
	wantKeys := []string{"svc-a/test-2/feature-y", "svc-a/test-4/Release", "svc-b/test-1/feature-x"}
	assertKeys(t, got, wantKeys)

	got = FilterMappings(mappings, user, nil)
	assertKeys(t, got, []string{"svc-a/test-1/release", "svc-a/test-2/feature-y", "svc-a/test-4/Release", "svc-b/test-1/feature-x"})

	got = FilterMappings(mappings, user, []string{" release ", "", "feature-y"})
	assertKeys(t, got, []string{"svc-a/test-4/Release", "svc-b/test-1/feature-x"})

	if got := FilterMappings(mappings, nil, nil); len(got) != 0 {
		t.Errorf("nil user: got %d mappings, want 0", len(got))
	}
}

func assertKeys(t *testing.T, got []DeploymentMapping, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d mappings, want %d: %v", len(got), len(want), keys(got))
	}
	for i, k := range keys(got) {
		if k != want[i] {
			t.Errorf("index %d: got %q, want %q", i, k, want[i])
		}
	}
}

func keys(ms []DeploymentMapping) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.ProjectID + "/" + m.EnvironmentID + "/" + m.Branch
	}
	return out
}

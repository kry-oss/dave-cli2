package api

import (
	"errors"
	"sort"
	"strings"
	"sync"
)

// DefaultIgnoredBranches is the branch list left out of "my mappings" views
// unless the user asks otherwise.
var DefaultIgnoredBranches = []string{"release"}

// IsUser reports whether updatedBy refers to this session's user. DAVE stores
// the full name ("Jane Doe") for OAuth users and a login name for others, so
// full name, email, username and subject are all accepted, case-insensitively.
func (s *SessionInfo) IsUser(updatedBy string) bool {
	if s == nil {
		return false
	}
	u := strings.TrimSpace(updatedBy)
	if u == "" {
		return false
	}
	for _, candidate := range []string{s.FullName, s.Email, s.Username, s.Subject} {
		if candidate != "" && strings.EqualFold(u, candidate) {
			return true
		}
	}
	return false
}

// FilterMappings keeps the mappings whose updatedBy matches user and whose
// branch is not in ignoreBranches. Branch comparison is case-sensitive, as
// git branch names are. Blank entries in ignoreBranches are skipped.
// The result is sorted by project, environment and branch.
func FilterMappings(mappings []DeploymentMapping, user *SessionInfo, ignoreBranches []string) []DeploymentMapping {
	ignored := make(map[string]bool, len(ignoreBranches))
	for _, b := range ignoreBranches {
		b = strings.TrimSpace(b)
		if b != "" {
			ignored[b] = true
		}
	}
	result := make([]DeploymentMapping, 0)
	for _, m := range mappings {
		if !user.IsUser(m.UpdatedBy) {
			continue
		}
		if ignored[m.Branch] {
			continue
		}
		result = append(result, m)
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].ProjectID != result[j].ProjectID {
			return result[i].ProjectID < result[j].ProjectID
		}
		if result[i].EnvironmentID != result[j].EnvironmentID {
			return result[i].EnvironmentID < result[j].EnvironmentID
		}
		return result[i].Branch < result[j].Branch
	})
	return result
}

// listAllMappingsWorkers bounds the parallel requests made by
// ListAllDeploymentMappings.
const listAllMappingsWorkers = 8

// AllMappingsResult is what ListAllDeploymentMappings returns: the mappings
// that loaded, plus the environments whose call failed.
type AllMappingsResult struct {
	Mappings []DeploymentMapping
	// FailedEnvs maps an environment ID to the error its call returned.
	FailedEnvs map[string]error
	// TotalEnvs is the number of environments that were queried.
	TotalEnvs int
}

// ListAllDeploymentMappings lists every environment and returns the
// deployment mappings of all of them. Wildcard mappings (environment "test-*")
// are not returned, because the per-environment call matches exact IDs.
//
// A failed per-environment call does not abort the load: its environment is
// recorded in FailedEnvs and the other results are kept. An ErrUnauthorized
// from any call is returned as the error so the caller can re-authenticate.
// An error listing the environments is returned as the error too.
func (c *Client) ListAllDeploymentMappings() (*AllMappingsResult, error) {
	envs, err := c.ListEnvironments()
	if err != nil {
		return nil, err
	}

	type result struct {
		index    int
		mappings []DeploymentMapping
		err      error
	}

	jobs := make(chan int)
	results := make(chan result, len(envs))
	var wg sync.WaitGroup
	for w := 0; w < listAllMappingsWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				mappings, err := c.ListEnvDeploymentMappings(envs[i].ID, false)
				for k := range mappings {
					if mappings[k].EnvironmentID == "" {
						mappings[k].EnvironmentID = envs[i].ID
					}
				}
				results <- result{index: i, mappings: mappings, err: err}
			}
		}()
	}
	for i := range envs {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	close(results)

	out := &AllMappingsResult{FailedEnvs: map[string]error{}, TotalEnvs: len(envs)}
	perEnv := make([][]DeploymentMapping, len(envs))
	for r := range results {
		if r.err != nil {
			var unauth ErrUnauthorized
			if errors.As(r.err, &unauth) {
				return nil, r.err
			}
			out.FailedEnvs[envs[r.index].ID] = r.err
			continue
		}
		perEnv[r.index] = r.mappings
	}
	for _, ms := range perEnv {
		out.Mappings = append(out.Mappings, ms...)
	}
	return out, nil
}

// FailedEnvIDs returns the IDs in FailedEnvs, sorted.
func (r *AllMappingsResult) FailedEnvIDs() []string {
	ids := make([]string, 0, len(r.FailedEnvs))
	for id := range r.FailedEnvs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

package api

import (
	"strings"
	"time"
)

// FlexTime unmarshals timestamps with or without a timezone offset.
type FlexTime struct{ time.Time }

func (t *FlexTime) UnmarshalJSON(data []byte) error {
	s := strings.Trim(string(data), `"`)
	if s == "null" || s == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05"} {
		if parsed, err := time.Parse(layout, s); err == nil {
			t.Time = parsed
			return nil
		}
	}
	return nil // ignore unparseable timestamps rather than failing
}

type SessionInfo struct {
	Subject  string   `json:"subject"`
	Email    string   `json:"email"`
	FullName string   `json:"fullName"`
	Username string   `json:"username"`
	Roles    []string `json:"roles"`
}

func (s *SessionInfo) HasRole(role string) bool {
	for _, r := range s.Roles {
		if r == role {
			return true
		}
	}
	return false
}

type Project struct {
	ID          string   `json:"id"`
	Repository  string   `json:"repository"`
	ServiceName string   `json:"serviceName"`
	CreatedAt   FlexTime `json:"createdAt"`
	UpdatedAt   FlexTime `json:"updatedAt"`
}

type ErrorResponse struct {
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
}

type OAuthDeviceLoginResponse struct {
	DeviceSessionID string   `json:"deviceSessionId"`
	UserCode        string   `json:"userCode"`
	VerificationURI string   `json:"verificationUri"`
	Expires         FlexTime `json:"expires"`
	Interval        int      `json:"interval"`
}

type OAuthSessionResponse struct {
	Status          string `json:"status"`
	DeviceSessionID string `json:"deviceSessionId,omitempty"`
	Expires         string `json:"expires,omitempty"`
}

type Release struct {
	ID         string                 `json:"id"`
	Branch     string                 `json:"branch"`
	CommitSHA  string                 `json:"commitHash"`
	Version    string                 `json:"version"`
	Attributes map[string]interface{} `json:"attributes"`
	CreatedAt  FlexTime               `json:"createdAt"`
}

// GHRunID extracts github_run_id from the attributes map.
func (r Release) GHRunID() string {
	if r.Attributes == nil {
		return ""
	}
	v, _ := r.Attributes["github_run_id"]
	s, _ := v.(string)
	return s
}

type CommitAuthor struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Date  string `json:"date"`
}

type ReleaseCommit struct {
	SHA      string       `json:"sha"`
	ShortSHA string       `json:"shortSha"`
	Message  string       `json:"message"`
	Link     string       `json:"link"`
	Author   CommitAuthor `json:"author"`
}

type ReleaseInfo struct {
	Release      Release       `json:"release"`
	Commit       ReleaseCommit `json:"commit"`
	IsHeadCommit bool          `json:"isHeadCommit"`
}

type CreateMappingRequest struct {
	EnvironmentID string `json:"environmentId"`
	Branch        string `json:"branch"`
	AutoDeploy    bool   `json:"autoDeploy"`
}

type UpdateMappingRequest struct {
	AutoDeploy bool   `json:"autoDeploy"`
	Branch     string `json:"branch"`
}

type CreateDeploymentRequest struct {
	EnvironmentID string `json:"environmentId"`
	ReleaseID     string `json:"releaseId"`
}

type DispatchBuildRequest struct {
	Ref string `json:"ref"`
}

type DeploymentMapping struct {
	ID             string   `json:"id"`
	ProjectID      string   `json:"projectId"`
	EnvironmentID  string   `json:"environmentId"`
	Branch         string   `json:"branch"`
	AutoDeploy     bool     `json:"autoDeploy"`
	UpdatedBy      string   `json:"updatedBy"`
	UpdatedAt      FlexTime `json:"updatedAt"`
	IsInterpolated bool     `json:"isInterpolated"`
}

type DeploymentCommits struct {
	FromCommit ReleaseCommit   `json:"fromCommit"`
	ToCommit   ReleaseCommit   `json:"toCommit"`
	Commits    []ReleaseCommit `json:"commits"`
}

type DeploymentInfo struct {
	Deployment                   Deployment         `json:"deployment"`
	PreviousSuccessfulDeployment *Deployment        `json:"previousSuccessfulDeployment"`
	DeploymentStatusList         []DeploymentStatus `json:"deploymentStatusList"`
	Commits                      *DeploymentCommits `json:"commits"`
}

type Environment struct {
	ID              string `json:"id"`
	EnvironmentType string `json:"environmentTypeId"`
}

type EnvironmentType struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type EnvironmentAttribute struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type DeploymentStatus struct {
	Status     string   `json:"status"`
	Conclusion string   `json:"conclusion"`
	HappenedAt FlexTime `json:"happenedAt"`
}

type Deployment struct {
	ID            string            `json:"id"`
	ProjectID     string            `json:"projectId"`
	ReleaseID     string            `json:"releaseId"`
	EnvironmentID string            `json:"environmentId"`
	GHRunID       string            `json:"ghRunId"`
	CreatedAt     FlexTime          `json:"createdAt"`
	LatestStatus  *DeploymentStatus `json:"latestStatus"`
}

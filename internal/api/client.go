package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/kry-oss/dave-cli2/internal/auth"
	"github.com/kry-oss/dave-cli2/internal/config"
)

// ErrUnauthorized is returned for 401 responses — triggers re-auth in the TUI.
type ErrUnauthorized struct{}

func (e ErrUnauthorized) Error() string { return "unauthorized" }

type Client struct {
	baseURL    string
	httpClient *http.Client
	config     *config.Config
}

func NewClient(cfg *config.Config) *Client {
	return &Client{
		baseURL:    cfg.BaseURL,
		httpClient: &http.Client{},
		config:     cfg,
	}
}

func (c *Client) doRequest(method, path string, body any, result any) error {
	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		reqBody = bytes.NewBuffer(data)
	}

	req, err := http.NewRequest(method, c.baseURL+path, reqBody)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	if c.config.HasAPIKey() {
		req.Header.Set("Dave-API-Key", c.config.APIKey)
	} else {
		sessionID, err := auth.GetSessionID()
		if err == nil && sessionID != "" {
			req.Header.Set("Cookie", "dave-session="+sessionID)
		}
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized{}
	}

	if resp.StatusCode >= 400 {
		var errResp ErrorResponse
		if json.Unmarshal(respBody, &errResp) == nil && errResp.Error.Message != "" {
			return fmt.Errorf("%s", errResp.Error.Message)
		}
		if len(respBody) > 0 {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
		}
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	if result != nil && len(respBody) > 0 {
		if err := json.Unmarshal(respBody, result); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}

	return nil
}

func (c *Client) Ping() error {
	return c.doRequest("GET", "/dave/ping", nil, nil)
}

func (c *Client) ListProjects() ([]Project, error) {
	var resp struct {
		Hits []Project `json:"hits"`
	}
	if err := c.doRequest("GET", "/dave/projects", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Hits, nil
}

func (c *Client) CreateProject(id, repository, serviceName string) error {
	body := struct {
		ID          string `json:"id"`
		Repository  string `json:"repository"`
		ServiceName string `json:"serviceName"`
	}{ID: id, Repository: repository, ServiceName: serviceName}
	return c.doRequest("POST", "/dave/projects", body, nil)
}

func (c *Client) DeleteProject(id string) error {
	return c.doRequest("DELETE", "/dave/projects/"+id, nil, nil)
}

func (c *Client) GetSession() (*SessionInfo, error) {
	var info SessionInfo
	if err := c.doRequest("GET", "/dave/misc/session", nil, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func (c *Client) OAuthDeviceLogin() (*OAuthDeviceLoginResponse, error) {
	var resp OAuthDeviceLoginResponse
	if err := c.doRequest("GET", "/dave/oauth/device_login", nil, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *Client) ListActiveBranches(projectID string) ([]string, error) {
	var resp struct {
		Hits []string `json:"hits"`
	}
	if err := c.doRequest("GET", "/dave/projects/"+projectID+"/releases/activebranches", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Hits, nil
}

func (c *Client) ListReleases(projectID, branch string, limit int) ([]Release, error) {
	path := fmt.Sprintf("/dave/projects/%s/releases?branch=%s&limit=%d", projectID, url.QueryEscape(branch), limit)
	var resp struct {
		Hits []Release `json:"hits"`
	}
	if err := c.doRequest("GET", path, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Hits, nil
}

func (c *Client) GetReleaseInfo(projectID, releaseID string) (*ReleaseInfo, error) {
	var info ReleaseInfo
	if err := c.doRequest("GET", "/dave/projects/"+projectID+"/releases/"+releaseID+"/info", nil, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func (c *Client) ListInterpolatedDeploymentMappings(projectID string) ([]DeploymentMapping, error) {
	var resp struct {
		Hits []DeploymentMapping `json:"hits"`
	}
	if err := c.doRequest("GET", "/dave/projects/"+projectID+"/deploymentmappings?interpolateWildcards=true", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Hits, nil
}

func (c *Client) ListDeploymentMappings(projectID string) ([]DeploymentMapping, error) {
	var resp struct {
		Hits []DeploymentMapping `json:"hits"`
	}
	if err := c.doRequest("GET", "/dave/projects/"+projectID+"/deploymentmappings", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Hits, nil
}

func (c *Client) ListEnvironments() ([]Environment, error) {
	var resp struct {
		Hits []Environment `json:"hits"`
	}
	if err := c.doRequest("GET", "/dave/environments", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Hits, nil
}

func (c *Client) ListEnvironmentTypes() ([]EnvironmentType, error) {
	var resp struct {
		Hits []EnvironmentType `json:"hits"`
	}
	if err := c.doRequest("GET", "/dave/environmenttypes", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Hits, nil
}

func (c *Client) CreateEnvironment(id, typeID string) error {
	body := struct {
		ID                string `json:"id"`
		EnvironmentTypeID string `json:"environmentTypeId"`
	}{ID: id, EnvironmentTypeID: typeID}
	return c.doRequest("POST", "/dave/environments", body, nil)
}

func (c *Client) ListDeployments(projectID, environment string, limit int) ([]Deployment, error) {
	path := fmt.Sprintf("/dave/projects/%s/deployments?environment=%s&limit=%d", projectID, url.QueryEscape(environment), limit)
	var resp struct {
		Hits []Deployment `json:"hits"`
	}
	if err := c.doRequest("GET", path, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Hits, nil
}

func (c *Client) CreateDeploymentMapping(projectID string, req CreateMappingRequest) (*DeploymentMapping, error) {
	var result DeploymentMapping
	if err := c.doRequest("POST", "/dave/projects/"+projectID+"/deploymentmappings?generateEvent=false", req, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GetDeploymentInfo(projectID, deploymentID string) (*DeploymentInfo, error) {
	var info DeploymentInfo
	if err := c.doRequest("GET", "/dave/projects/"+projectID+"/deployments/"+deploymentID+"/info", nil, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func (c *Client) ListEnvDeploymentMappings(envID string, excludeRelease bool) ([]DeploymentMapping, error) {
	path := "/dave/environments/" + envID + "/deploymentmappings"
	if excludeRelease {
		path += "?exclude_branches=release"
	}
	var resp struct {
		Hits []DeploymentMapping `json:"hits"`
	}
	if err := c.doRequest("GET", path, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Hits, nil
}

func (c *Client) ListEnvDeployments(envID string, limit int) ([]Deployment, error) {
	path := fmt.Sprintf("/dave/environments/%s/deployments?limit=%d", envID, limit)
	var resp struct {
		Hits []Deployment `json:"hits"`
	}
	if err := c.doRequest("GET", path, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Hits, nil
}

func (c *Client) GetEnvironmentAttributes(envID string) ([]EnvironmentAttribute, error) {
	var resp struct {
		Hits []EnvironmentAttribute `json:"hits"`
	}
	if err := c.doRequest("GET", "/dave/environments/"+envID+"/attributes", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Hits, nil
}

func (c *Client) CreateEnvironmentAttribute(envID string, attr EnvironmentAttribute) error {
	return c.doRequest("POST", "/dave/environments/"+envID+"/attributes", attr, nil)
}

func (c *Client) UpdateEnvironmentAttribute(envID string, attr EnvironmentAttribute) error {
	return c.doRequest("PUT", "/dave/environments/"+envID+"/attributes/"+attr.Key, attr, nil)
}

func (c *Client) DeleteEnvironmentAttribute(envID, key string) error {
	return c.doRequest("DELETE", "/dave/environments/"+envID+"/attributes/"+key, nil, nil)
}

func (c *Client) DeleteEnvironment(id string) error {
	return c.doRequest("DELETE", "/dave/environments/"+id, nil, nil)
}

func (c *Client) DeleteDeploymentMapping(projectID, mappingID string) error {
	return c.doRequest("DELETE", "/dave/projects/"+projectID+"/deploymentmappings/"+mappingID, nil, nil)
}

func (c *Client) UpdateDeploymentMapping(projectID, mappingID string, req UpdateMappingRequest) error {
	return c.doRequest("PUT", "/dave/projects/"+projectID+"/deploymentmappings/"+mappingID+"?generateEvent=false", req, nil)
}

func (c *Client) CreateDeployment(projectID string, req CreateDeploymentRequest) error {
	return c.doRequest("POST", "/dave/projects/"+projectID+"/deployments", req, nil)
}

func (c *Client) DispatchBuild(projectID string, req DispatchBuildRequest) error {
	return c.doRequest("POST", "/dave/projects/"+projectID+"/dispatch_build", req, nil)
}

func (c *Client) IsAdmin(projectID string) (bool, error) {
	var result bool
	if err := c.doRequest("GET", "/dave/projects/"+projectID+"/isadmin", nil, &result); err != nil {
		return false, err
	}
	return result, nil
}

func (c *Client) GetOAuthSession(sessionID string) (*OAuthSessionResponse, error) {
	var resp OAuthSessionResponse
	if err := c.doRequest("GET", "/dave/oauth/device_login/"+sessionID, nil, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

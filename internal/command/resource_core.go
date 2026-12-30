package command

import (
	"net/http"

	"github.com/maximhq/bifrost/cli/internal/client"
)

// coreResources holds the model, inference, provider and governance part of resourceRegistry.
var coreResources = map[string]resourceDescriptor{
	"models": {
		Description: "discover gateway and catalog models",
		Actions: map[string]resourceAction{
			"list":           {Method: http.MethodGet, Path: "/v1/models", Auth: client.AuthInference},
			"info":           {Method: http.MethodGet, Path: "/api/models/details", Auth: client.AuthManagement},
			"details":        {Method: http.MethodGet, Path: "/api/models/details", Auth: client.AuthManagement},
			"parameters":     {Method: http.MethodGet, Path: "/api/models/parameters", Auth: client.AuthManagement},
			"base":           {Method: http.MethodGet, Path: "/api/models/base", Auth: client.AuthManagement},
			"catalog-update": {Method: http.MethodPut, Path: "/api/models/catalog", Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
			"claude-pricing": {Method: http.MethodGet, Path: "/v1/models", Auth: client.AuthInference},
		},
	},
	"model-groups": {
		Description: "list routable Bifrost model IDs",
		Actions:     readOnlyListActionWithAuth("/v1/models", client.AuthInference),
	},
	"responses": {
		Description: "create and manage stored Responses API results",
		Actions: map[string]resourceAction{
			"create":       {Method: http.MethodPost, Path: "/v1/responses", Auth: client.AuthInference, AcceptsBody: true, NeedsBody: true},
			"get":          {Method: http.MethodGet, Path: "/v1/responses/{response_id}", Arguments: []string{"response-id"}, Auth: client.AuthInference},
			"delete":       {Method: http.MethodDelete, Path: "/v1/responses/{response_id}", Arguments: []string{"response-id"}, Auth: client.AuthInference, Destructive: true},
			"cancel":       {Method: http.MethodPost, Path: "/v1/responses/{response_id}/cancel", Arguments: []string{"response-id"}, Auth: client.AuthInference, Destructive: true},
			"input-items":  {Method: http.MethodGet, Path: "/v1/responses/{response_id}/input_items", Arguments: []string{"response-id"}, Auth: client.AuthInference},
			"count-tokens": {Method: http.MethodPost, Path: "/v1/responses/input_tokens", Auth: client.AuthInference, AcceptsBody: true, NeedsBody: true},
			"compact":      {Method: http.MethodPost, Path: "/v1/responses/compact", Auth: client.AuthInference, AcceptsBody: true, NeedsBody: true},
		},
	},
	"videos": {
		Description: "create and manage video generations",
		Actions: map[string]resourceAction{
			"list":     {Method: http.MethodGet, Path: "/v1/videos", Auth: client.AuthInference},
			"create":   {Method: http.MethodPost, Path: "/v1/videos", Auth: client.AuthInference, AcceptsBody: true, NeedsBody: true},
			"edit":     {Method: http.MethodPost, Path: "/v1/videos/edits", Auth: client.AuthInference, AcceptsBody: true, NeedsBody: true},
			"get":      {Method: http.MethodGet, Path: "/v1/videos/{video_id}", Arguments: []string{"video-id"}, Auth: client.AuthInference},
			"download": {Method: http.MethodGet, Path: "/v1/videos/{video_id}/content", Arguments: []string{"video-id"}, Auth: client.AuthInference},
			"delete":   {Method: http.MethodDelete, Path: "/v1/videos/{video_id}", Arguments: []string{"video-id"}, Auth: client.AuthInference, Destructive: true},
			"remix":    {Method: http.MethodPost, Path: "/v1/videos/{video_id}/remix", Arguments: []string{"video-id"}, Auth: client.AuthInference, AcceptsBody: true, NeedsBody: true},
		},
	},
	"providers": {
		Description: "manage configured providers",
		Actions: withActions(crudActions("/api/providers", "provider", client.AuthManagement), map[string]resourceAction{
			"refresh-models": {Method: http.MethodPost, Path: "/api/providers/{provider}/refresh-models", Arguments: []string{"provider"}, Auth: client.AuthManagement},
		}),
	},
	"credentials": {
		Description: "manage provider credentials",
		Actions: map[string]resourceAction{
			"list":           {Method: http.MethodGet, Path: "/api/providers/{provider}/keys", Arguments: []string{"provider"}, Auth: client.AuthManagement},
			"get":            {Method: http.MethodGet, Path: "/api/providers/{provider}/keys/{key_id}", Arguments: []string{"provider", "key-id"}, Auth: client.AuthManagement},
			"create":         {Method: http.MethodPost, Path: "/api/providers/{provider}/keys", Arguments: []string{"provider"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
			"update":         {Method: http.MethodPut, Path: "/api/providers/{provider}/keys/{key_id}", Arguments: []string{"provider", "key-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
			"delete":         {Method: http.MethodDelete, Path: "/api/providers/{provider}/keys/{key_id}", Arguments: []string{"provider", "key-id"}, Auth: client.AuthManagement, Destructive: true},
			"refresh-models": {Method: http.MethodPost, Path: "/api/providers/{provider}/keys/{key_id}/refresh-models", Arguments: []string{"provider", "key-id"}, Auth: client.AuthManagement},
		},
	},
	"virtual-keys": {
		Description: "manage inference virtual keys",
		Actions: withActions(crudActions("/api/governance/virtual-keys", "vk_id", client.AuthManagement), map[string]resourceAction{
			"assigned":               {Method: http.MethodGet, Path: "/api/agent/virtual-keys", Auth: client.AuthAgent},
			"generate":               {Method: http.MethodPost, Path: "/api/governance/virtual-keys", Auth: client.AuthManagement, AcceptsBody: true},
			"info":                   {Method: http.MethodGet, Path: "/api/governance/virtual-keys/{vk_id}", Arguments: []string{"vk-id"}, Auth: client.AuthManagement},
			"rotate":                 {Method: http.MethodPost, Path: "/api/governance/virtual-keys/{vk_id}/rotate", Arguments: []string{"vk-id"}, Auth: client.AuthManagement, Destructive: true},
			"rotate-all":             {Method: http.MethodPost, Path: "/api/governance/virtual-keys/rotate", Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true, Destructive: true},
			"quota":                  {Method: http.MethodGet, Path: "/api/governance/virtual-keys/quota", Auth: client.AuthInference},
			"users":                  {Method: http.MethodGet, Path: "/api/governance/virtual-keys/{vk_id}/users", Arguments: []string{"vk-id"}, Auth: client.AuthManagement},
			"attach-users":           {Method: http.MethodPost, Path: "/api/governance/virtual-keys/{vk_id}/users", Arguments: []string{"vk-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
			"detach-user":            {Method: http.MethodDelete, Path: "/api/governance/virtual-keys/{vk_id}/users/{user_id}", Arguments: []string{"vk-id", "user-id"}, Auth: client.AuthManagement, Destructive: true},
			"reveal":                 {Method: http.MethodGet, Path: "/api/governance/virtual-keys/{vk_id}/reveal", Arguments: []string{"vk-id"}, Auth: client.AuthManagement},
			"copy":                   {Method: http.MethodGet, Path: "/api/governance/virtual-keys/{vk_id}/copy", Arguments: []string{"vk-id"}, Auth: client.AuthManagement},
			"set-budget-override":    {Method: http.MethodPut, Path: "/api/governance/virtual-keys/{vk_id}/budgets/{budget_id}/override", Arguments: []string{"vk-id", "budget-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
			"delete-budget-override": {Method: http.MethodDelete, Path: "/api/governance/virtual-keys/{vk_id}/budgets/{budget_id}/override", Arguments: []string{"vk-id", "budget-id"}, Auth: client.AuthManagement, Destructive: true},
		}),
	},
	"teams": {Description: "manage governance teams", Actions: withActions(crudActions("/api/governance/teams", "team_id", client.AuthManagement), map[string]resourceAction{
		"access-profile":                       {Method: http.MethodGet, Path: "/api/governance/teams/{team_id}/access-profile", Auth: client.AuthManagement, Arguments: []string{"team-id"}},
		"attach-access-profile":                {Method: http.MethodPost, Path: "/api/governance/teams/{team_id}/access-profile", Auth: client.AuthManagement, Arguments: []string{"team-id"}, AcceptsBody: true, NeedsBody: true},
		"detach-access-profile":                {Method: http.MethodDelete, Path: "/api/governance/teams/{team_id}/access-profile", Auth: client.AuthManagement, Arguments: []string{"team-id"}, Destructive: true},
		"migrate-access-profile":               {Method: http.MethodPost, Path: "/api/governance/teams/{team_id}/access-profile/migrate", Auth: client.AuthManagement, Arguments: []string{"team-id"}, AcceptsBody: true, NeedsBody: true, Destructive: true},
		"adopt-virtual-key":                    {Method: http.MethodPost, Path: "/api/governance/teams/{team_id}/access-profile/virtual-keys/{vk_id}", Auth: client.AuthManagement, Arguments: []string{"team-id", "vk-id"}, AcceptsBody: true, NeedsBody: true},
		"override-access-profile-budget":       {Method: http.MethodPut, Path: "/api/governance/teams/{team_id}/access-profile/budgets/{budget_id}/override", Auth: client.AuthManagement, Arguments: []string{"team-id", "budget-id"}, AcceptsBody: true, NeedsBody: true},
		"clear-access-profile-budget-override": {Method: http.MethodDelete, Path: "/api/governance/teams/{team_id}/access-profile/budgets/{budget_id}/override", Auth: client.AuthManagement, Arguments: []string{"team-id", "budget-id"}, Destructive: true},
		"access-profile-limits":                {Method: http.MethodGet, Path: "/api/governance/teams/access-profiles", Auth: client.AuthManagement},

		"members":         {Method: http.MethodGet, Path: "/api/governance/teams/{team_id}/members", Arguments: []string{"team-id"}, Auth: client.AuthManagement},
		"add-member":      {Method: http.MethodPost, Path: "/api/governance/teams/{team_id}/members", Arguments: []string{"team-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
		"remove-member":   {Method: http.MethodDelete, Path: "/api/governance/teams/{team_id}/members/{user_id}", Arguments: []string{"team-id", "user-id"}, Auth: client.AuthManagement, Destructive: true},
		"customers":       {Method: http.MethodGet, Path: "/api/governance/teams/{team_id}/customers", Arguments: []string{"team-id"}, Auth: client.AuthManagement},
		"attach-customer": {Method: http.MethodPost, Path: "/api/governance/teams/{team_id}/customers", Arguments: []string{"team-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
		"detach-customer": {Method: http.MethodDelete, Path: "/api/governance/teams/{team_id}/customers/{customer_id}", Arguments: []string{"team-id", "customer-id"}, Auth: client.AuthManagement, Destructive: true},
	})},
	"customers": {Description: "manage governance customers", Actions: withActions(crudActions("/api/governance/customers", "customer_id", client.AuthManagement), map[string]resourceAction{
		"access-profile":                       {Method: http.MethodGet, Path: "/api/governance/customers/{customer_id}/access-profile", Auth: client.AuthManagement, Arguments: []string{"customer-id"}},
		"attach-access-profile":                {Method: http.MethodPost, Path: "/api/governance/customers/{customer_id}/access-profile", Auth: client.AuthManagement, Arguments: []string{"customer-id"}, AcceptsBody: true, NeedsBody: true},
		"detach-access-profile":                {Method: http.MethodDelete, Path: "/api/governance/customers/{customer_id}/access-profile", Auth: client.AuthManagement, Arguments: []string{"customer-id"}, Destructive: true},
		"migrate-access-profile":               {Method: http.MethodPost, Path: "/api/governance/customers/{customer_id}/access-profile/migrate", Auth: client.AuthManagement, Arguments: []string{"customer-id"}, AcceptsBody: true, NeedsBody: true, Destructive: true},
		"adopt-virtual-key":                    {Method: http.MethodPost, Path: "/api/governance/customers/{customer_id}/access-profile/virtual-keys/{vk_id}", Auth: client.AuthManagement, Arguments: []string{"customer-id", "vk-id"}, AcceptsBody: true, NeedsBody: true},
		"override-access-profile-budget":       {Method: http.MethodPut, Path: "/api/governance/customers/{customer_id}/access-profile/budgets/{budget_id}/override", Auth: client.AuthManagement, Arguments: []string{"customer-id", "budget-id"}, AcceptsBody: true, NeedsBody: true},
		"clear-access-profile-budget-override": {Method: http.MethodDelete, Path: "/api/governance/customers/{customer_id}/access-profile/budgets/{budget_id}/override", Auth: client.AuthManagement, Arguments: []string{"customer-id", "budget-id"}, Destructive: true},
		"access-profile-limits":                {Method: http.MethodGet, Path: "/api/governance/customers/access-profiles", Auth: client.AuthManagement},

		"teams":          {Method: http.MethodGet, Path: "/api/governance/customers/{customer_id}/teams", Arguments: []string{"customer-id"}, Auth: client.AuthManagement},
		"business-units": {Method: http.MethodGet, Path: "/api/governance/customers/{customer_id}/business-units", Arguments: []string{"customer-id"}, Auth: client.AuthManagement},
	})},
	"users": {Description: "manage Enterprise users", Actions: map[string]resourceAction{
		"entity-access-profiles": {Method: http.MethodGet, Path: "/api/governance/users/{user_id}/entity-access-profiles", Auth: client.AuthManagement, Arguments: []string{"user-id"}},

		"me":   {Method: http.MethodGet, Path: "/api/governance/users/me", Auth: client.AuthManagement},
		"rank": {Method: http.MethodGet, Path: "/api/governance/users/me/rank", Auth: client.AuthManagement},

		"list":           {Method: http.MethodGet, Path: "/api/governance/users", Auth: client.AuthManagement},
		"get":            {Method: http.MethodGet, Path: "/api/governance/users/{user_id}", Arguments: []string{"user-id"}, Auth: client.AuthManagement},
		"get-by-email":   {Method: http.MethodGet, Path: "/api/governance/users/email/{email}", Arguments: []string{"email"}, Auth: client.AuthManagement},
		"create":         {Method: http.MethodPost, Path: "/api/governance/users", Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
		"delete":         {Method: http.MethodDelete, Path: "/api/governance/users/{user_id}", Arguments: []string{"user-id"}, Auth: client.AuthManagement, Destructive: true},
		"teams":          {Method: http.MethodGet, Path: "/api/governance/users/{user_id}/teams", Arguments: []string{"user-id"}, Auth: client.AuthManagement},
		"set-teams":      {Method: http.MethodPut, Path: "/api/governance/users/{user_id}/teams", Arguments: []string{"user-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
		"business-units": {Method: http.MethodGet, Path: "/api/governance/users/{user_id}/business-units", Arguments: []string{"user-id"}, Auth: client.AuthManagement},
		"set-role":       {Method: http.MethodPut, Path: "/api/governance/users/{user_id}/role", Arguments: []string{"user-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
		"permissions":    {Method: http.MethodGet, Path: "/api/governance/users/me/permissions", Auth: client.AuthManagement},
		"vk-policy":      {Method: http.MethodGet, Path: "/api/governance/users/me/vk-creation-policy", Auth: client.AuthManagement},
	}},
	"management-keys": {Description: "manage Enterprise administrative API keys", Actions: crudActions("/api/api-keys", "id", client.AuthManagement)},
	"model-configs":   {Description: "manage governance model configurations", Actions: crudActions("/api/governance/model-configs", "mc_id", client.AuthManagement)},
	"pricing-overrides": {Description: "manage governance pricing overrides", Actions: map[string]resourceAction{
		"list":   {Method: http.MethodGet, Path: "/api/governance/pricing-overrides", Auth: client.AuthManagement},
		"create": {Method: http.MethodPost, Path: "/api/governance/pricing-overrides", Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
		"update": {Method: http.MethodPut, Path: "/api/governance/pricing-overrides/{id}", Arguments: []string{"id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
		"delete": {Method: http.MethodDelete, Path: "/api/governance/pricing-overrides/{id}", Arguments: []string{"id"}, Auth: client.AuthManagement, Destructive: true},
	}},
	"governance-providers": {Description: "manage provider-level governance", Actions: map[string]resourceAction{
		"list":   {Method: http.MethodGet, Path: "/api/governance/providers", Auth: client.AuthManagement},
		"update": {Method: http.MethodPut, Path: "/api/governance/providers/{provider_name}", Arguments: []string{"provider-name"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
		"delete": {Method: http.MethodDelete, Path: "/api/governance/providers/{provider_name}", Arguments: []string{"provider-name"}, Auth: client.AuthManagement, Destructive: true},
	}},
	"budgets":     {Description: "inspect effective governance budgets", Actions: readOnlyListAction("/api/governance/budgets")},
	"rate-limits": {Description: "inspect effective governance rate limits", Actions: readOnlyListAction("/api/governance/rate-limits")},
	"business-units": {Description: "manage Enterprise business units", Actions: withActions(crudActions("/api/governance/business-units", "business_unit_id", client.AuthManagement), map[string]resourceAction{
		"access-profile":                       {Method: http.MethodGet, Path: "/api/governance/business-units/{business_unit_id}/access-profile", Auth: client.AuthManagement, Arguments: []string{"business-unit-id"}},
		"attach-access-profile":                {Method: http.MethodPost, Path: "/api/governance/business-units/{business_unit_id}/access-profile", Auth: client.AuthManagement, Arguments: []string{"business-unit-id"}, AcceptsBody: true, NeedsBody: true},
		"detach-access-profile":                {Method: http.MethodDelete, Path: "/api/governance/business-units/{business_unit_id}/access-profile", Auth: client.AuthManagement, Arguments: []string{"business-unit-id"}, Destructive: true},
		"migrate-access-profile":               {Method: http.MethodPost, Path: "/api/governance/business-units/{business_unit_id}/access-profile/migrate", Auth: client.AuthManagement, Arguments: []string{"business-unit-id"}, AcceptsBody: true, NeedsBody: true, Destructive: true},
		"adopt-virtual-key":                    {Method: http.MethodPost, Path: "/api/governance/business-units/{business_unit_id}/access-profile/virtual-keys/{vk_id}", Auth: client.AuthManagement, Arguments: []string{"business-unit-id", "vk-id"}, AcceptsBody: true, NeedsBody: true},
		"override-access-profile-budget":       {Method: http.MethodPut, Path: "/api/governance/business-units/{business_unit_id}/access-profile/budgets/{budget_id}/override", Auth: client.AuthManagement, Arguments: []string{"business-unit-id", "budget-id"}, AcceptsBody: true, NeedsBody: true},
		"clear-access-profile-budget-override": {Method: http.MethodDelete, Path: "/api/governance/business-units/{business_unit_id}/access-profile/budgets/{budget_id}/override", Auth: client.AuthManagement, Arguments: []string{"business-unit-id", "budget-id"}, Destructive: true},
		"access-profile-limits":                {Method: http.MethodGet, Path: "/api/governance/business-units/access-profiles", Auth: client.AuthManagement},

		"users":             {Method: http.MethodGet, Path: "/api/governance/business-units/{business_unit_id}/users", Arguments: []string{"business-unit-id"}, Auth: client.AuthManagement},
		"add-user":          {Method: http.MethodPost, Path: "/api/governance/business-units/{business_unit_id}/users", Arguments: []string{"business-unit-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
		"remove-user":       {Method: http.MethodDelete, Path: "/api/governance/business-units/{business_unit_id}/users/{user_id}", Arguments: []string{"business-unit-id", "user-id"}, Auth: client.AuthManagement, Destructive: true},
		"customers":         {Method: http.MethodGet, Path: "/api/governance/business-units/{business_unit_id}/customers", Arguments: []string{"business-unit-id"}, Auth: client.AuthManagement},
		"attach-customer":   {Method: http.MethodPost, Path: "/api/governance/business-units/{business_unit_id}/customers", Arguments: []string{"business-unit-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
		"detach-customer":   {Method: http.MethodDelete, Path: "/api/governance/business-units/{business_unit_id}/customers/{customer_id}", Arguments: []string{"business-unit-id", "customer-id"}, Auth: client.AuthManagement, Destructive: true},
		"create-governance": {Method: http.MethodPost, Path: "/api/governance/business-units/{business_unit_id}/governance", Arguments: []string{"business-unit-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
		"update-governance": {Method: http.MethodPut, Path: "/api/governance/business-units/{business_unit_id}/governance", Arguments: []string{"business-unit-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
		"delete-governance": {Method: http.MethodDelete, Path: "/api/governance/business-units/{business_unit_id}/governance", Arguments: []string{"business-unit-id"}, Auth: client.AuthManagement, Destructive: true},
	})},
	"projects": {Description: "manage Enterprise governance projects", Actions: withActions(crudActions("/api/governance/projects", "project_id", client.AuthManagement), map[string]resourceAction{
		"members":       {Method: http.MethodGet, Path: "/api/governance/projects/{project_id}/members", Arguments: []string{"project-id"}, Auth: client.AuthManagement},
		"add-members":   {Method: http.MethodPost, Path: "/api/governance/projects/{project_id}/members", Arguments: []string{"project-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
		"update-member": {Method: http.MethodPut, Path: "/api/governance/projects/{project_id}/members/{member_id}", Arguments: []string{"project-id", "member-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
		"remove-member": {Method: http.MethodDelete, Path: "/api/governance/projects/{project_id}/members/{member_id}", Arguments: []string{"project-id", "member-id"}, Auth: client.AuthManagement, Destructive: true},
	})},
	"roles": {Description: "manage Enterprise RBAC roles", Actions: withActions(crudActions("/api/governance/rbac/roles", "role_id", client.AuthManagement), map[string]resourceAction{
		"permissions":     {Method: http.MethodGet, Path: "/api/governance/rbac/roles/{role_id}/permissions", Arguments: []string{"role-id"}, Auth: client.AuthManagement},
		"set-permissions": {Method: http.MethodPut, Path: "/api/governance/rbac/roles/{role_id}/permissions", Arguments: []string{"role-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
	})},
	"rbac": {Description: "inspect Enterprise RBAC metadata", Actions: map[string]resourceAction{
		"resources":   {Method: http.MethodGet, Path: "/api/governance/rbac/resources", Auth: client.AuthManagement},
		"operations":  {Method: http.MethodGet, Path: "/api/governance/rbac/operations", Auth: client.AuthManagement},
		"permissions": {Method: http.MethodGet, Path: "/api/governance/rbac/permissions", Auth: client.AuthManagement},
	}},
	"access-profiles": {Description: "manage Enterprise access profiles", Actions: withActions(crudActions("/api/governance/access-profiles", "profile_id", client.AuthManagement), map[string]resourceAction{
		"attach-roles": {Method: http.MethodPost, Path: "/api/governance/access-profiles/{profile_id}/roles", Arguments: []string{"profile-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
		"detach-role":  {Method: http.MethodDelete, Path: "/api/governance/access-profiles/{profile_id}/roles/{role_id}", Arguments: []string{"profile-id", "role-id"}, Auth: client.AuthManagement, Destructive: true},
		"propagate":    {Method: http.MethodPost, Path: "/api/governance/access-profiles/{profile_id}/propagate", Arguments: []string{"profile-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true, Destructive: true},
		"clone":        {Method: http.MethodPost, Path: "/api/governance/access-profiles/{profile_id}/clone", Arguments: []string{"profile-id"}, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
		"activate":     {Method: http.MethodPut, Path: "/api/governance/access-profiles/{profile_id}/activate", Arguments: []string{"profile-id"}, Auth: client.AuthManagement},
		"deactivate":   {Method: http.MethodPut, Path: "/api/governance/access-profiles/{profile_id}/deactivate", Arguments: []string{"profile-id"}, Auth: client.AuthManagement, Destructive: true},
		"versions":     {Method: http.MethodGet, Path: "/api/governance/access-profiles/{profile_id}/versions", Arguments: []string{"profile-id"}, Auth: client.AuthManagement},
		"version":      {Method: http.MethodGet, Path: "/api/governance/access-profiles/{profile_id}/versions/{version}", Arguments: []string{"profile-id", "version"}, Auth: client.AuthManagement},
		"audit-logs":   {Method: http.MethodGet, Path: "/api/governance/access-profiles/{profile_id}/audit-logs", Arguments: []string{"profile-id"}, Auth: client.AuthManagement},
	})},
	"audit-logs": {Description: "inspect Enterprise administrative audit logs", Actions: map[string]resourceAction{
		"list":        {Method: http.MethodGet, Path: "/api/governance/audit-logs", Auth: client.AuthManagement},
		"get":         {Method: http.MethodGet, Path: "/api/governance/audit-logs/{id}", Arguments: []string{"id"}, Auth: client.AuthManagement},
		"filter-data": {Method: http.MethodGet, Path: "/api/governance/audit-logs/filterdata", Auth: client.AuthManagement},
		"export":      {Method: http.MethodGet, Path: "/api/governance/audit-logs/export", Auth: client.AuthManagement},
		"verify":      {Method: http.MethodGet, Path: "/api/governance/audit-logs/{id}/verify", Arguments: []string{"id"}, Auth: client.AuthManagement},
	}},
}

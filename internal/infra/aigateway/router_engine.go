package aigateway

import (
	"context"
	cryptorand "crypto/rand"
	"math/big"

	domain "github.com/guliangiam/guliangiam/internal/domain/aigateway"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// DefaultRouterEngine is the reference implementation of domain.RouterEngine.
//
// Resolution flow:
//  1. Look up the model alias by name (org-scoped exact match; cross-org
//     ListAll scan only when orgID is empty).
//  2. Fetch all routes for that alias.
//  3. Resolve route → model → provider → health; filter open circuits.
//  4. Among survivors, pick highest priority; within same priority, weighted
//     random — simple weighted round-robin.
//
// Advanced features (per-request health probing, cooldown tracking,
// region/presence-aware routing) are future work and can be swapped in
// without touching GatewayService.
type DefaultRouterEngine struct {
	AliasesRepo   domain.AliasesRepo
	RoutesRepo    domain.RoutesRepo
	ProvidersRepo domain.ProvidersRepo
	ModelsRepo    domain.ModelsRepo
	HealthRepo    domain.ProviderHealthRepo
}

func NewDefaultRouterEngine(
	aliases domain.AliasesRepo,
	routes domain.RoutesRepo,
	providers domain.ProvidersRepo,
	models domain.ModelsRepo,
	health domain.ProviderHealthRepo,
) *DefaultRouterEngine {
	return &DefaultRouterEngine{
		AliasesRepo: aliases, RoutesRepo: routes,
		ProvidersRepo: providers, ModelsRepo: models, HealthRepo: health,
	}
}

type resolvedRoute struct {
	route    *domain.LlmRoute
	provider *domain.LlmProvider
	model    *domain.LlmModel
	health   *domain.ProviderHealth
}

func (e *DefaultRouterEngine) Resolve(ctx context.Context, orgID, alias string, req *domain.CanonicalRequest) (*domain.RouteResolution, error) {
	// 1. Alias lookup — orgID 非空时只允许本组织精确匹配，绝不跨组织 fallback；
	// orgID 为空（平台级调用）才允许 ListAll 扫描。
	var a *domain.LlmModelAlias
	if orgID != "" {
		found, err := e.AliasesRepo.GetByName(ctx, orgID, alias)
		if err != nil {
			if apperrors.FromError(err).Code != apperrors.CodeNotFound {
				return nil, apperrors.WrapInternalf(err, "lookup alias %s for organization %s", alias, orgID)
			}
			return nil, apperrors.NewUnavailablef("alias %s not found", alias)
		}
		a = found
	} else {
		all, err := e.AliasesRepo.ListAll(ctx)
		if err != nil {
			return nil, apperrors.WrapInternalf(err, "list aliases for alias %s", alias)
		}
		for _, oa := range all {
			if oa.Alias == alias {
				a = oa
				break
			}
		}
	}
	if a == nil || !a.IsAvailable() {
		return nil, apperrors.NewUnavailablef("alias %s not found", alias)
	}

	if orgID != "" && a.OrganizationID != orgID {
		return nil, apperrors.NewUnauthorized("alias organization mismatch")
	}

	// 2. Routes — 优先使用带可信组织谓词的窄能力（MySQL 无 RLS）。
	var routes []*domain.LlmRoute
	var err error
	if scoped, ok := e.RoutesRepo.(domain.TenantScopedRoutesRepo); ok && orgID != "" {
		routes, err = scoped.ListByAliasForOrganization(ctx, orgID, a.ID)
	} else {
		routes, err = e.RoutesRepo.ListByAlias(ctx, a.ID)
	}
	if err != nil {
		return nil, apperrors.WrapInternalf(err, "list routes for alias %s", alias)
	}
	if len(routes) == 0 {
		return nil, apperrors.NewUnavailablef("no routes for alias %s", alias)
	}

	healthByProvider := make(map[string]*domain.ProviderHealth)
	if orgID != "" {
		healthRows, healthErr := e.HealthRepo.ListByOrganization(ctx, orgID)
		if healthErr != nil {
			return nil, apperrors.WrapInternalf(healthErr, "list provider health for organization %s", orgID)
		}
		for _, h := range healthRows {
			if h != nil {
				healthByProvider[h.ProviderID] = h
			}
		}
	}

	// 3. 解析 chain + 过滤不可用实体与熔断；自定义 repo 回退路径也必须排斥外租户路由。
	var cands []resolvedRoute
	for _, r := range routes {
		if r == nil || (orgID != "" && r.OrganizationID != orgID) ||
			r.Status != domain.RouteStatusActive || r.DeletedAt != nil {
			continue
		}

		var model *domain.LlmModel
		if scoped, ok := e.ModelsRepo.(domain.TenantScopedModelsRepo); ok && orgID != "" {
			model, err = scoped.GetByIDForOrganization(ctx, orgID, r.ModelID)
		} else {
			model, err = e.ModelsRepo.GetByID(ctx, r.ModelID)
		}
		if err != nil {
			return nil, apperrors.WrapInternalf(err, "lookup model %s", r.ModelID)
		}
		if model == nil || (orgID != "" && model.OrganizationID != orgID) || !model.CanAcceptTraffic() {
			continue
		}

		var provider *domain.LlmProvider
		if scoped, ok := e.ProvidersRepo.(domain.TenantScopedProvidersRepo); ok && orgID != "" {
			provider, err = scoped.GetByIDForOrganization(ctx, orgID, model.ProviderID)
		} else {
			provider, err = e.ProvidersRepo.GetByID(ctx, model.ProviderID)
		}
		if err != nil {
			return nil, apperrors.WrapInternalf(err, "lookup provider %s", model.ProviderID)
		}
		if provider == nil || (orgID != "" && provider.OrganizationID != orgID) ||
			!provider.IsAvailable() || provider.DeletedAt != nil {
			continue
		}

		var health *domain.ProviderHealth
		if orgID != "" {
			health = healthByProvider[provider.ID]
		} else {
			health, err = e.HealthRepo.GetByProvider(ctx, provider.ID)
			if err != nil {
				return nil, apperrors.WrapInternalf(err, "lookup provider health %s", provider.ID)
			}
		}
		if health != nil && health.State == domain.HealthStateOpen {
			continue
		}
		cands = append(cands, resolvedRoute{
			route: r, provider: provider, model: model, health: health,
		})
	}

	if len(cands) == 0 {
		return nil, apperrors.NewUnavailablef("all routes for alias %s are unhealthy", alias)
	}

	// 4. Priority + weighted random
	choice := pickWeighted(cands)

	return &domain.RouteResolution{
		Provider:     choice.provider,
		Model:        choice.model,
		Route:        choice.route,
		Health:       choice.health,
		ProtocolFace: inferProtocolFace(choice.provider.ProviderType),
	}, nil
}

func pickWeighted(cands []resolvedRoute) resolvedRoute {
	// Highest priority
	maxP := cands[0].route.Priority
	for _, c := range cands {
		if c.route.Priority > maxP {
			maxP = c.route.Priority
		}
	}

	var top []resolvedRoute
	for _, c := range cands {
		if c.route.Priority == maxP {
			top = append(top, c)
		}
	}

	if len(top) == 1 {
		return top[0]
	}

	// Weighted random
	var totalWeight int
	for _, c := range top {
		w := c.route.Weight
		if w <= 0 {
			w = 1
		}
		totalWeight += w
	}

	if totalWeight <= 0 {
		return top[secureWeightedIntN(len(top))]
	}

	r := secureWeightedIntN(totalWeight)
	var cum int
	for _, c := range top {
		w := c.route.Weight
		if w <= 0 {
			w = 1
		}
		cum += w
		if r < cum {
			return c
		}
	}
	return top[len(top)-1]
}

// secureWeightedIntN 返回 [0,n) 的密码学安全随机整数，供同优先级路由候选的
// 加权选择使用（gosec G404：math/rand 不是安全随机源）。
//
// 路由加权只影响流量分布、不是认证/授权安全边界，因此在异常路径上保持可用：
// n<=1 时唯一合法下标为 0；crypto/rand 不可用（主流平台由 getrandom 支撑，
// 实际不会失败）时确定性返回 0 以选择首个候选，而不是退回 math/rand。
func secureWeightedIntN(n int) int {
	if n <= 1 {
		return 0
	}
	v, err := cryptorand.Int(cryptorand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

// inferProtocolFace maps providerType → protocolFace.
//
// Unknown types default to "openai" because OpenAI-compatible is the most
// common adapter surface in the industry.
func inferProtocolFace(providerType string) string {
	switch providerType {
	case "anthropic", "claude":
		return "anthropic"
	case "gemini", "google_generative_ai":
		return "gemini"
	case "ollama", "vllm", "local":
		return "openai"
	default:
		return "openai"
	}
}

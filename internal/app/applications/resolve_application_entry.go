package applications

import (
	"context"
	"strings"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/applications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

// GetApplicationPublicBySlugOnly 只凭应用 slug 定位登录入口，用于
// `GET /api/v1/applications/resolve?appSlug=`（ownerSlug 省略）。
//
// 它是访问入口地址 `/login/{应用slug}` 能成立的依据：管理员写的地址里未必带组织段，
// 而登录页必须先知道应用与所属组织才能渲染品牌并提交登录。返回体只带公开投影，
// 外加所属组织 slug（组织段与登录请求的 organizationSlug 都需要它）。
//
// 歧义处理：slug 的唯一约束只在组织内（uq_applications_org_slug），跨组织同名时
// 不猜、不返回任意一条，直接要求调用方补 ownerSlug。
func (s *Service) GetApplicationPublicBySlugOnly(ctx context.Context, appSlug string) (*ApplicationPublicDetail, error) {
	appSlug = strings.TrimSpace(appSlug)
	if appSlug == "" {
		return nil, apperrors.NewInvalidArgument("application slug is required")
	}

	var detail *ApplicationPublicDetail
	var lookupErr error
	// 与 GetApplicationByOrgAndSlug 同一模式：匿名发现没有会话租户上下文，
	// 读作用域提升为 System 且事务只读；应用投影仍按 organization_id 显式取。
	err := s.UOW.WithinTransaction(tenantctx.System(ctx), func(ctx context.Context, tx appuow.UnitOfWork) error {
		reader, ok := tx.Applications().(domain.SlugEntryReader)
		if !ok {
			lookupErr = apperrors.NewInvalidArgument("ownerSlug is required: application-slug-only lookup is unavailable")
			return lookupErr
		}

		// limit 2：第三条永远不会被读到，够判定「唯一 / 歧义」。
		matches, err := reader.FindEntryByApplicationSlug(ctx, appSlug, 2)
		if err != nil {
			return err
		}

		switch len(matches) {
		case 0:
			lookupErr = apperrors.NewNotFound("application not found: " + appSlug)
			return lookupErr
		case 1:
			application, err := tx.Applications().GetByOrganizationAndSlug(ctx, matches[0].OrganizationID, appSlug)
			if err != nil {
				if !isNotFoundError(err) {
					return err
				}
				lookupErr = apperrors.NewNotFound("application not found: " + appSlug)
				return lookupErr
			}

			// 组织级停用位参与四态判定（§4.5 取严）：入口只带应用 slug 时，
			// 组织 ID 来自 DB 可信匹配行，仍按 ID 读取，不使用任何请求入参。
			organizationDisableSignin := false
			if organization, orgErr := tx.Organizations().GetByID(ctx, matches[0].OrganizationID); orgErr == nil {
				organizationDisableSignin = organization.DisableSignin
			} else if !isNotFoundError(orgErr) {
				return orgErr
			}

			detail = withOrganizationSlug(
				toPublicDetail(application, organizationDisableSignin),
				matches[0].OrganizationSlug,
			)
			return nil
		default:
			lookupErr = apperrors.NewInvalidArgument("application slug is ambiguous: " + appSlug + ", ownerSlug is required")
			return lookupErr
		}
	})
	if err != nil {
		if lookupErr != nil {
			return nil, lookupErr
		}
		return nil, err
	}

	return detail, nil
}

func withOrganizationSlug(detail *ApplicationPublicDetail, organizationSlug string) *ApplicationPublicDetail {
	if detail != nil {
		detail.OrganizationSlug = organizationSlug
	}
	return detail
}

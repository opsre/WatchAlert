package services

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"watchAlert/internal/models"
	"watchAlert/internal/types"
)

type oidcUserIdentity struct {
	LegacyID string
	UserID   string
	Username string
	Email    string
	Phone    string
}

func resolveOIDCUserIdentity(issuer string, userinfo *types.RespOidcUserInfo) (oidcUserIdentity, error) {
	identity := oidcUserIdentity{LegacyID: strings.TrimSpace(userinfo.Id)}
	subject := identity.LegacyID
	if subject == "" {
		subject = strings.TrimSpace(userinfo.Sub)
	}
	if subject == "" {
		return identity, fmt.Errorf("身份提供方未返回可用的用户标识")
	}

	if identity.LegacyID != "" {
		// Casdoor 既有用户以 id 作为 username，保持原映射，避免升级后重复建号。
		identity.Username = identity.LegacyID
	} else {
		identity.Username = firstNonEmpty(
			userinfo.PreferredUsername,
			userinfo.Username,
			userinfo.Email,
			userinfo.Attributes.Email,
			subject,
			userinfo.Name,
			userinfo.Attributes.Name,
		)
		sum := sha256.Sum256([]byte(issuer + "\x00" + subject))
		identity.UserID = "oidc-" + hex.EncodeToString(sum[:16])
	}
	identity.Email = firstNonEmpty(userinfo.Email, userinfo.Attributes.Email)
	identity.Phone = firstNonEmpty(userinfo.PhoneNumber, userinfo.Attributes.PhoneNum)
	return identity, nil
}

func (os oidcService) findOIDCUser(identity oidcUserIdentity) (models.Member, bool, error) {
	if identity.LegacyID == "" {
		return os.ctx.DB.User().GetByUserID(identity.UserID)
	}

	user, found, err := os.ctx.DB.User().Get("", identity.LegacyID, "", "")
	if found {
		return user, true, nil
	}
	if err != nil && err.Error() != "用户不存在" {
		return user, false, err
	}
	return models.Member{}, false, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

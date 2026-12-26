package domain_test

import (
	"testing"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/stretchr/testify/assert"
)

func TestAdminGroups(t *testing.T) {
	admins := domain.NewAdminGroups([]string{" oa-admins ", "", "oa-admins", "platform"})
	assert.Equal(t, domain.AdminGroups{"oa-admins", "platform"}, admins)

	assert.True(t, admins.Grants([]string{"eng", "oa-admins"}))
	assert.False(t, admins.Grants([]string{"OA-ADMINS", "oa-admins-readonly"}), "names match exactly")
	assert.False(t, admins.Grants(nil))
	assert.False(t, domain.NewAdminGroups(nil).Grants([]string{"oa-admins"}), "no configured group means no admin")
	assert.False(t, domain.NewAdminGroups([]string{""}).Grants([]string{""}))
}

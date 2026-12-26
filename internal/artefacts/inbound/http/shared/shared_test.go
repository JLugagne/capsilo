package shared_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/shared"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdminControlErrorsMapToStatusAndCode(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrStorageQuotaExceeded, http.StatusConflict, "QUOTA_EXCEEDED"},
		{domain.ErrQuotaExceeded, http.StatusRequestEntityTooLarge, domain.ErrQuotaExceeded.Code},
		{domain.ErrPublicAccessDisabled, http.StatusBadRequest, "PUBLIC_ACCESS_DISABLED"},
		{domain.ErrPublicAccessNotAllowed, http.StatusForbidden, "PUBLIC_ACCESS_NOT_ALLOWED"},
		{domain.ErrInvalidUserQuota, http.StatusBadRequest, "INVALID_QUOTA"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		shared.WriteDomainError(rec, httptest.NewRequest(http.MethodPut, "/", nil), c.err)
		assert.Equal(t, c.status, rec.Code, c.code)
		var body httpjson.ErrorBody
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, c.code, body.Code)
	}
}

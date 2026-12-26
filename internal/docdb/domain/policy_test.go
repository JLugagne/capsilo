package domain_test

import (
	"encoding/json"
	"testing"

	"github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRulesPolicyForDefaultsToOwnerWrite(t *testing.T) {
	var empty domain.Rules
	assert.Equal(t, domain.PolicyOwnerWrite, empty.PolicyFor("votes"))

	r := domain.Rules{Default: domain.PolicyOpen, Collections: map[string]domain.Policy{"votes": domain.PolicyAppendOnly}}
	assert.Equal(t, domain.PolicyAppendOnly, r.PolicyFor("votes"))
	assert.Equal(t, domain.PolicyOpen, r.PolicyFor("notes"))
}

func TestRulesAccessFor(t *testing.T) {
	contributor := domain.Caller{Principal: "u1", CanWrite: true}
	reader := domain.Caller{Principal: "u2"}
	editor := domain.Caller{Principal: "u3", CanWrite: true, Privileged: true}

	cases := []struct {
		name   string
		policy domain.Policy
		caller domain.Caller
		want   domain.Access
	}{
		{"reader can never write", domain.PolicyOpen, reader, domain.Access{Principal: "u2", Write: domain.WriteNone}},
		{"open lets contributors write anything", domain.PolicyOpen, contributor, domain.Access{Principal: "u1", Write: domain.WriteAny}},
		{"owner_write limits contributors to their docs", domain.PolicyOwnerWrite, contributor, domain.Access{Principal: "u1", Write: domain.WriteOwn}},
		{"append_only only creates", domain.PolicyAppendOnly, contributor, domain.Access{Principal: "u1", Write: domain.WriteCreateOnly}},
		{"read_own hides others docs", domain.PolicyReadOwn, contributor, domain.Access{Principal: "u1", Write: domain.WriteOwn, ReadOwnOnly: true}},
		{"read_own hides others docs from readers too", domain.PolicyReadOwn, reader, domain.Access{Principal: "u2", Write: domain.WriteNone, ReadOwnOnly: true}},
		{"editor_only blocks contributors", domain.PolicyEditorOnly, contributor, domain.Access{Principal: "u1", Write: domain.WriteNone}},
		{"editors bypass every policy", domain.PolicyReadOwn, editor, domain.Access{Principal: "u3", Write: domain.WriteAny}},
		{"editors bypass editor_only", domain.PolicyEditorOnly, editor, domain.Access{Principal: "u3", Write: domain.WriteAny}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := domain.Rules{Default: tc.policy}
			assert.Equal(t, tc.want, r.AccessFor("c", tc.caller))
		})
	}
}

func TestRulesAccessForAnonymousWithoutIdentityCannotOwn(t *testing.T) {
	anon := domain.Caller{CanWrite: true}
	r := domain.Rules{Default: domain.PolicyOwnerWrite}
	assert.Equal(t, domain.WriteCreateOnly, r.AccessFor("c", anon).Write)
}

func TestRulesValidate(t *testing.T) {
	require.NoError(t, domain.Rules{}.Validate())
	require.NoError(t, domain.Rules{Default: domain.PolicyOpen, Collections: map[string]domain.Policy{"votes": domain.PolicyReadOwn}}.Validate())

	assert.ErrorIs(t, domain.Rules{Default: "everyone"}.Validate(), domain.ErrInvalidRules)
	assert.ErrorIs(t, domain.Rules{Collections: map[string]domain.Policy{"bad name!": domain.PolicyOpen}}.Validate(), domain.ErrInvalidRules)
	assert.ErrorIs(t, domain.Rules{Collections: map[string]domain.Policy{"ok": "nope"}}.Validate(), domain.ErrInvalidRules)

	tooMany := domain.Rules{Collections: map[string]domain.Policy{}}
	for i := range 65 {
		tooMany.Collections[string(rune('a'+i%26))+string(rune('a'+i/26))] = domain.PolicyOpen
	}
	assert.ErrorIs(t, tooMany.Validate(), domain.ErrInvalidRules)
}

func TestRulesJSONRoundTrip(t *testing.T) {
	raw := []byte(`{"default":"open","collections":{"votes":"append_only"}}`)
	var r domain.Rules
	require.NoError(t, json.Unmarshal(raw, &r))
	assert.Equal(t, domain.PolicyAppendOnly, r.PolicyFor("votes"))
	out, err := json.Marshal(r)
	require.NoError(t, err)
	assert.JSONEq(t, string(raw), string(out))
}

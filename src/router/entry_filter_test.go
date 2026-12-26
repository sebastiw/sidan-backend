package router

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/sebastiw/sidan-backend/src/models"
)

func TestExtractMemberIDFromSig(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	assert.Equal(t, n(68), extractMemberIDFromSig("#68"))
	assert.Nil(t, extractMemberIDFromSig("P68"))
	assert.Nil(t, extractMemberIDFromSig("S68"))
	assert.Nil(t, extractMemberIDFromSig("B68"))
	assert.Nil(t, extractMemberIDFromSig(" 68"))
	assert.Nil(t, extractMemberIDFromSig("#"))
	assert.Nil(t, extractMemberIDFromSig("#x"))
	assert.Nil(t, extractMemberIDFromSig(""))
	assert.Nil(t, extractMemberIDFromSig("  "))
}

func TestFilterEntryMessage_ProspectIsNotMemberWithSameNumber(t *testing.T) {
	viewer := int64(68)
	entry := func(sig string) *models.Entry {
		return &models.Entry{Sig: sig, Msg: "hello", Permissions: []models.Permission{{UserId: 7}}}
	}

	own := entry("#68")
	FilterEntryMessage(own, &viewer)
	assert.Contains(t, own.Msg, "hemlis Till #7")

	for _, sig := range []string{"P68", "S68"} {
		e := entry(sig)
		FilterEntryMessage(e, &viewer)
		assert.Equal(t, "hemlis", e.Msg, sig)
		assert.Equal(t, "", e.Sig, sig)
	}
}

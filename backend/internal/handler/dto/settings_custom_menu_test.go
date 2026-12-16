package dto

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseCustomMenuItemsPreservesUserContextCompatibility(t *testing.T) {
	items := ParseCustomMenuItems(`[
		{"id":"legacy","label":"Legacy","url":"https://legacy.example.com","visibility":"user","sort_order":0},
		{"id":"isolated","label":"Canvas","url":"https://canvas.vote520.com","visibility":"admin","sort_order":1,"pass_user_context":false}
	]`)

	require.Len(t, items, 2)
	require.Nil(t, items[0].PassUserContext)
	require.False(t, items[0].OpenInNewTab)
	require.NotNil(t, items[1].PassUserContext)
	require.False(t, *items[1].PassUserContext)
}

func TestParseCustomMenuItemsPreservesOpenInNewTab(t *testing.T) {
	items := ParseCustomMenuItems(`[
		{"id":"shop","label":"Recharge","url":"https://wzyp.cn/shop/NW7XCXK8","visibility":"user","sort_order":0,"open_in_new_tab":true}
	]`)

	require.Len(t, items, 1)
	require.True(t, items[0].OpenInNewTab)
}

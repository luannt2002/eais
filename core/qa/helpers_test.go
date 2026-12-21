package qa

import "github.com/luannt2002/eais/core/contracts"

func principalForTest() contracts.Principal {
	return contracts.Principal{ID: "u1", TenantID: "t1"}
}

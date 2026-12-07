// Package v3 contains the "v3" software upgrade: Cosmos SDK v0.50 -> v0.53,
// ibc-go v8 -> v10, wasmd v0.54 -> v0.61 (wasmvm 2 -> 3), CometBFT v0.38.27.
//
// The handler only runs the module migrations. Among them:
//   - ibc core 6 -> 8 (removes the channel-upgrade state; fails if a channel is
//     in FLUSHING or FLUSHCOMPLETE),
//   - transfer 5 -> 6 (denom traces to denoms).
//
// The stores of the removed capability module and ICS-29 fee middleware are
// deleted (ibc-go v10 has neither). No store is added.
package v3

import (
	"context"

	storetypes "cosmossdk.io/store/types"
	upgradetypes "cosmossdk.io/x/upgrade/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"

	"medasdigital/app/upgrades"
)

// UpgradeName is the name of the governance upgrade plan.
const UpgradeName = "v3"

// Store keys of the modules removed in v3. The packages are gone from ibc-go
// v10, so the names are spelled out: capabilitytypes.StoreKey of
// github.com/cosmos/ibc-go/modules/capability and ibcfeetypes.StoreKey of
// ibc-go v8 modules/apps/29-fee.
const (
	CapabilityStoreKey = "capability"
	FeeIBCStoreKey     = "feeibc"
)

var Upgrade = upgrades.Upgrade{
	UpgradeName:          UpgradeName,
	CreateUpgradeHandler: CreateUpgradeHandler,
	StoreUpgrades: storetypes.StoreUpgrades{
		Deleted: []string{CapabilityStoreKey, FeeIBCStoreKey},
	},
}

func CreateUpgradeHandler(mm *module.Manager, configurator module.Configurator) upgradetypes.UpgradeHandler {
	return func(ctx context.Context, plan upgradetypes.Plan, fromVM module.VersionMap) (module.VersionMap, error) {
		logger := sdk.UnwrapSDKContext(ctx).Logger().With("upgrade", UpgradeName)
		logger.Info("running upgrade handler", "height", plan.Height)

		// RunMigrations iterates over the modules of the module manager only, so the
		// entries of the removed modules in fromVM are ignored. x/upgrade keeps their
		// old entries in its version map (SetModuleVersionMap only writes); they
		// remain visible in `query upgrade module-versions` and do no harm.
		toVM, err := mm.RunMigrations(ctx, configurator, fromVM)
		if err != nil {
			return nil, err
		}
		logger.Info("upgrade handler finished", "modules", len(toVM))
		return toVM, nil
	}
}

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
)

const stockUsage = "usage: stock | stock add <product-id> <quantity> [<product-id> <quantity>...]"

func runStockCommand(ctx context.Context, store *stockStore, args []string, out io.Writer) error {
	if len(args) == 0 || args[0] != "stock" {
		return errors.New(stockUsage)
	}

	if len(args) > 1 {
		pairs := args[2:]
		if args[1] != "add" || len(pairs) == 0 || len(pairs)%2 != 0 {
			return errors.New(stockUsage)
		}
		var items []checkoutItem
		for i := 0; i < len(pairs); i += 2 {
			if _, known := catalog[pairs[i]]; !known {
				return fmt.Errorf("unknown product %q", pairs[i])
			}
			quantity, err := strconv.Atoi(pairs[i+1])
			if err != nil || quantity == 0 {
				return fmt.Errorf("invalid quantity %q", pairs[i+1])
			}
			items = append(items, checkoutItem{ProductID: pairs[i], Quantity: quantity})
		}
		if err := store.move(ctx, items, "manual", ""); err != nil {
			return err
		}
	}

	levels, err := store.levels(ctx)
	if err != nil {
		return err
	}
	for _, id := range slices.Sorted(maps.Keys(levels)) {
		fmt.Fprintf(out, "%-24s %d\n", id, levels[id])
	}
	return nil
}

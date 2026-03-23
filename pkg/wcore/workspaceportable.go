// Copyright 2026, Command Line Inc.
// SPDX-License-Identifier: Apache-2.0

package wcore

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/wavetermdev/waveterm/pkg/waveobj"
	"github.com/wavetermdev/waveterm/pkg/wstore"
)

const PortableWorkspaceSchemaVersion = 1

type PortableWorkspace struct {
	SchemaVersion  int                    `json:"schemaVersion"`
	Icon           string                 `json:"icon,omitempty"`
	Color          string                 `json:"color,omitempty"`
	Meta           waveobj.MetaMapType    `json:"meta,omitempty"`
	ActiveTabIndex int                    `json:"activeTabIndex,omitempty"`
	Tabs           []PortableWorkspaceTab `json:"tabs"`
}

type PortableWorkspaceTab struct {
	Name              string                   `json:"name"`
	Meta              waveobj.MetaMapType      `json:"meta,omitempty"`
	Layout            *PortableWorkspaceLayout `json:"layout"`
	Blocks            []PortableWorkspaceBlock `json:"blocks"`
	FocusedBlockKey   string                   `json:"focusedBlockKey,omitempty"`
	MagnifiedBlockKey string                   `json:"magnifiedBlockKey,omitempty"`
}

type PortableWorkspaceLayout struct {
	FlexDirection string                    `json:"flexDirection"`
	Size          float64                   `json:"size"`
	BlockKey      string                    `json:"blockKey,omitempty"`
	Children      []PortableWorkspaceLayout `json:"children,omitempty"`
}

type PortableWorkspaceBlock struct {
	Key         string                   `json:"key"`
	Meta        waveobj.MetaMapType      `json:"meta,omitempty"`
	RuntimeOpts *waveobj.RuntimeOpts     `json:"runtimeOpts,omitempty"`
	Stickers    []*waveobj.StickerType   `json:"stickers,omitempty"`
	SubBlocks   []PortableWorkspaceBlock `json:"subBlocks,omitempty"`
}

type layoutNodeSnapshot struct {
	ID            string                `json:"id"`
	Data          *layoutNodeData       `json:"data,omitempty"`
	Children      []*layoutNodeSnapshot `json:"children,omitempty"`
	FlexDirection string                `json:"flexDirection"`
	Size          float64               `json:"size"`
}

type layoutNodeData struct {
	BlockId string `json:"blockId"`
}

type layoutNodeImport struct {
	ID            string              `json:"id"`
	Data          *layoutNodeData     `json:"data,omitempty"`
	Children      []*layoutNodeImport `json:"children,omitempty"`
	FlexDirection string              `json:"flexDirection"`
	Size          float64             `json:"size"`
}

func ExportWorkspace(ctx context.Context, workspaceId string) (*PortableWorkspace, error) {
	return wstore.WithTxRtn(ctx, func(tx *wstore.TxWrap) (*PortableWorkspace, error) {
		workspace, err := wstore.DBMustGet[*waveobj.Workspace](tx.Context(), workspaceId)
		if err != nil {
			return nil, fmt.Errorf("error getting workspace: %w", err)
		}
		if len(workspace.TabIds) == 0 {
			return nil, fmt.Errorf("workspace has no tabs")
		}

		rtn := &PortableWorkspace{
			SchemaVersion: PortableWorkspaceSchemaVersion,
			Icon:          workspace.Icon,
			Color:         workspace.Color,
			Meta:          cloneJSON(workspace.Meta),
			Tabs:          make([]PortableWorkspaceTab, 0, len(workspace.TabIds)),
		}

		for idx, tabId := range workspace.TabIds {
			if workspace.ActiveTabId == tabId {
				rtn.ActiveTabIndex = idx
			}

			tab, err := wstore.DBMustGet[*waveobj.Tab](tx.Context(), tabId)
			if err != nil {
				return nil, fmt.Errorf("error getting tab %s: %w", tabId, err)
			}
			layoutState, err := wstore.DBMustGet[*waveobj.LayoutState](tx.Context(), tab.LayoutState)
			if err != nil {
				return nil, fmt.Errorf("error getting layout state %s: %w", tab.LayoutState, err)
			}

			rootNode, err := decodeLayoutNodeSnapshot(layoutState.RootNode)
			if err != nil {
				return nil, fmt.Errorf("error decoding layout for tab %s: %w", tabId, err)
			}
			if rootNode == nil {
				return nil, fmt.Errorf("tab %s has empty layout", tabId)
			}
			layoutBlockIDs := make(map[string]bool)
			collectSnapshotBlockIDs(rootNode, layoutBlockIDs)

			blockKeyByID := make(map[string]string, len(layoutBlockIDs))
			blocks := make([]PortableWorkspaceBlock, 0, len(layoutBlockIDs))
			blockCounter := 1
			for _, blockId := range tab.BlockIds {
				if !layoutBlockIDs[blockId] {
					continue
				}
				key := fmt.Sprintf("block_%d", blockCounter)
				blockCounter++
				blockKeyByID[blockId] = key
				portBlock, err := exportPortableBlock(tx.Context(), blockId, key)
				if err != nil {
					return nil, err
				}
				blocks = append(blocks, *portBlock)
			}

			layout, err := exportPortableLayout(rootNode, blockKeyByID)
			if err != nil {
				return nil, fmt.Errorf("error exporting layout for tab %s: %w", tabId, err)
			}
			focusedBlockKey := blockKeyForNode(rootNode, layoutState.FocusedNodeId, blockKeyByID)
			magnifiedBlockKey := blockKeyForNode(rootNode, layoutState.MagnifiedNodeId, blockKeyByID)

			rtn.Tabs = append(rtn.Tabs, PortableWorkspaceTab{
				Name:              tab.Name,
				Meta:              cloneJSON(tab.Meta),
				Layout:            layout,
				Blocks:            blocks,
				FocusedBlockKey:   focusedBlockKey,
				MagnifiedBlockKey: magnifiedBlockKey,
			})
		}

		return rtn, nil
	})
}

func ImportWorkspace(ctx context.Context, workspaceName string, jsonPayload string) (string, error) {
	return wstore.WithTxRtn(ctx, func(tx *wstore.TxWrap) (string, error) {
		if workspaceName == "" {
			return "", fmt.Errorf("workspace name cannot be empty")
		}

		var portable PortableWorkspace
		if err := json.Unmarshal([]byte(jsonPayload), &portable); err != nil {
			return "", fmt.Errorf("invalid workspace json: %w", err)
		}
		if err := validatePortableWorkspace(&portable); err != nil {
			return "", err
		}

		workspace, err := CreateWorkspace(tx.Context(), workspaceName, portable.Icon, portable.Color, false, true)
		if err != nil {
			return "", fmt.Errorf("error creating workspace: %w", err)
		}
		workspace.Meta = cloneJSON(portable.Meta)
		if err := wstore.DBUpdate(tx.Context(), workspace); err != nil {
			return "", fmt.Errorf("error updating workspace meta: %w", err)
		}

		if len(workspace.TabIds) == 0 {
			return "", fmt.Errorf("created workspace has no tabs")
		}

		createdTabIds := make([]string, 0, len(portable.Tabs))
		for idx, portableTab := range portable.Tabs {
			var tab *waveobj.Tab
			if idx == 0 {
				existingTab, err := wstore.DBMustGet[*waveobj.Tab](tx.Context(), workspace.TabIds[0])
				if err != nil {
					return "", fmt.Errorf("error loading initial tab: %w", err)
				}
				existingTab.Name = portableTab.Name
				existingTab.Meta = cloneJSON(portableTab.Meta)
				if err := wstore.DBUpdate(tx.Context(), existingTab); err != nil {
					return "", fmt.Errorf("error updating initial tab: %w", err)
				}
				tab = existingTab
			} else {
				newTab, err := createTabObj(tx.Context(), workspace.OID, portableTab.Name, cloneJSON(portableTab.Meta))
				if err != nil {
					return "", fmt.Errorf("error creating imported tab: %w", err)
				}
				tab = newTab
			}

			if err := importPortableTab(tx.Context(), tab, &portableTab); err != nil {
				return "", err
			}
			createdTabIds = append(createdTabIds, tab.OID)
		}

		workspace, err = wstore.DBMustGet[*waveobj.Workspace](tx.Context(), workspace.OID)
		if err != nil {
			return "", fmt.Errorf("error reloading workspace: %w", err)
		}
		if portable.ActiveTabIndex < 0 || portable.ActiveTabIndex >= len(createdTabIds) {
			workspace.ActiveTabId = createdTabIds[0]
		} else {
			workspace.ActiveTabId = createdTabIds[portable.ActiveTabIndex]
		}
		if err := wstore.DBUpdate(tx.Context(), workspace); err != nil {
			return "", fmt.Errorf("error updating active tab: %w", err)
		}

		return workspace.OID, nil
	})
}

func exportPortableBlock(ctx context.Context, blockId string, key string) (*PortableWorkspaceBlock, error) {
	block, err := wstore.DBMustGet[*waveobj.Block](ctx, blockId)
	if err != nil {
		return nil, fmt.Errorf("error getting block %s: %w", blockId, err)
	}
	rtn := &PortableWorkspaceBlock{
		Key:         key,
		Meta:        cloneJSON(block.Meta),
		RuntimeOpts: cloneJSON(block.RuntimeOpts),
		Stickers:    cloneJSON(block.Stickers),
		SubBlocks:   make([]PortableWorkspaceBlock, 0, len(block.SubBlockIds)),
	}
	for idx, subBlockId := range block.SubBlockIds {
		subKey := fmt.Sprintf("%s_sub_%d", key, idx+1)
		subBlock, err := exportPortableBlock(ctx, subBlockId, subKey)
		if err != nil {
			return nil, err
		}
		rtn.SubBlocks = append(rtn.SubBlocks, *subBlock)
	}
	return rtn, nil
}

func decodeLayoutNodeSnapshot(root any) (*layoutNodeSnapshot, error) {
	if root == nil {
		return nil, nil
	}
	barr, err := json.Marshal(root)
	if err != nil {
		return nil, err
	}
	var node layoutNodeSnapshot
	if err := json.Unmarshal(barr, &node); err != nil {
		return nil, err
	}
	return &node, nil
}

func exportPortableLayout(node *layoutNodeSnapshot, blockKeyByID map[string]string) (*PortableWorkspaceLayout, error) {
	if node == nil {
		return nil, fmt.Errorf("layout node is nil")
	}
	rtn := &PortableWorkspaceLayout{
		FlexDirection: node.FlexDirection,
		Size:          node.Size,
	}
	if node.Data != nil && node.Data.BlockId != "" {
		blockKey, ok := blockKeyByID[node.Data.BlockId]
		if !ok {
			return nil, fmt.Errorf("layout references unknown block %s", node.Data.BlockId)
		}
		rtn.BlockKey = blockKey
		return rtn, nil
	}
	if len(node.Children) == 0 {
		return nil, fmt.Errorf("layout node %s has no block and no children", node.ID)
	}
	rtn.Children = make([]PortableWorkspaceLayout, 0, len(node.Children))
	for _, child := range node.Children {
		portChild, err := exportPortableLayout(child, blockKeyByID)
		if err != nil {
			return nil, err
		}
		rtn.Children = append(rtn.Children, *portChild)
	}
	return rtn, nil
}

func blockKeyForNode(node *layoutNodeSnapshot, targetNodeId string, blockKeyByID map[string]string) string {
	if node == nil || targetNodeId == "" {
		return ""
	}
	if node.ID == targetNodeId && node.Data != nil {
		return blockKeyByID[node.Data.BlockId]
	}
	for _, child := range node.Children {
		if blockKey := blockKeyForNode(child, targetNodeId, blockKeyByID); blockKey != "" {
			return blockKey
		}
	}
	return ""
}

func collectSnapshotBlockIDs(node *layoutNodeSnapshot, blockIDs map[string]bool) {
	if node == nil {
		return
	}
	if node.Data != nil && node.Data.BlockId != "" {
		blockIDs[node.Data.BlockId] = true
	}
	for _, child := range node.Children {
		collectSnapshotBlockIDs(child, blockIDs)
	}
}

func validatePortableWorkspace(portable *PortableWorkspace) error {
	if portable == nil {
		return fmt.Errorf("workspace payload is empty")
	}
	if portable.SchemaVersion == 0 {
		portable.SchemaVersion = PortableWorkspaceSchemaVersion
	}
	if portable.SchemaVersion != PortableWorkspaceSchemaVersion {
		return fmt.Errorf("unsupported workspace schema version: %d", portable.SchemaVersion)
	}
	if len(portable.Tabs) == 0 {
		return fmt.Errorf("workspace must contain at least one tab")
	}
	for _, tab := range portable.Tabs {
		if tab.Layout == nil {
			return fmt.Errorf("tab %q is missing layout", tab.Name)
		}
		blockKeys := make(map[string]bool, len(tab.Blocks))
		for _, block := range tab.Blocks {
			if block.Key == "" {
				return fmt.Errorf("tab %q contains a block with no key", tab.Name)
			}
			if blockKeys[block.Key] {
				return fmt.Errorf("tab %q contains duplicate block key %q", tab.Name, block.Key)
			}
			blockKeys[block.Key] = true
		}
		layoutKeys := make([]string, 0)
		if err := collectLayoutBlockKeys(tab.Layout, &layoutKeys); err != nil {
			return fmt.Errorf("tab %q has invalid layout: %w", tab.Name, err)
		}
		for _, layoutKey := range layoutKeys {
			if !blockKeys[layoutKey] {
				return fmt.Errorf("tab %q layout references unknown block key %q", tab.Name, layoutKey)
			}
		}
		if tab.FocusedBlockKey != "" && !blockKeys[tab.FocusedBlockKey] {
			return fmt.Errorf("tab %q references unknown focused block key %q", tab.Name, tab.FocusedBlockKey)
		}
		if tab.MagnifiedBlockKey != "" && !blockKeys[tab.MagnifiedBlockKey] {
			return fmt.Errorf("tab %q references unknown magnified block key %q", tab.Name, tab.MagnifiedBlockKey)
		}
	}
	return nil
}

func collectLayoutBlockKeys(node *PortableWorkspaceLayout, keys *[]string) error {
	if node == nil {
		return fmt.Errorf("layout node is nil")
	}
	if node.BlockKey != "" {
		if len(node.Children) > 0 {
			return fmt.Errorf("layout node %q cannot have both blockKey and children", node.BlockKey)
		}
		*keys = append(*keys, node.BlockKey)
		return nil
	}
	if len(node.Children) == 0 {
		return fmt.Errorf("layout group node must have children")
	}
	if node.FlexDirection != "row" && node.FlexDirection != "column" {
		return fmt.Errorf("invalid flexDirection %q", node.FlexDirection)
	}
	for idx := range node.Children {
		if err := collectLayoutBlockKeys(&node.Children[idx], keys); err != nil {
			return err
		}
	}
	return nil
}

func importPortableTab(ctx context.Context, tab *waveobj.Tab, portableTab *PortableWorkspaceTab) error {
	if tab == nil || portableTab == nil {
		return fmt.Errorf("tab import data is nil")
	}

	blockIdByKey := make(map[string]string, len(portableTab.Blocks))
	for _, portableBlock := range portableTab.Blocks {
		block, err := importPortableBlock(ctx, tab.OID, "", &portableBlock)
		if err != nil {
			return err
		}
		blockIdByKey[portableBlock.Key] = block.OID
	}

	layoutState, err := wstore.DBMustGet[*waveobj.LayoutState](ctx, tab.LayoutState)
	if err != nil {
		return fmt.Errorf("error getting tab layout state: %w", err)
	}

	rootNode, leafOrder, focusedNodeId, magnifiedNodeId, err := importPortableLayout(portableTab.Layout, blockIdByKey, portableTab.FocusedBlockKey, portableTab.MagnifiedBlockKey)
	if err != nil {
		return err
	}
	layoutState.RootNode = rootNode
	layoutState.LeafOrder = &leafOrder
	layoutState.FocusedNodeId = focusedNodeId
	layoutState.MagnifiedNodeId = magnifiedNodeId
	layoutState.PendingBackendActions = nil
	if err := wstore.DBUpdate(ctx, layoutState); err != nil {
		return fmt.Errorf("error updating layout state: %w", err)
	}
	return nil
}

func importPortableBlock(ctx context.Context, tabId string, parentBlockId string, portableBlock *PortableWorkspaceBlock) (*waveobj.Block, error) {
	if portableBlock == nil {
		return nil, fmt.Errorf("portable block is nil")
	}

	blockDef := &waveobj.BlockDef{Meta: cloneJSON(portableBlock.Meta)}
	var (
		block *waveobj.Block
		err   error
	)
	if parentBlockId == "" {
		block, err = CreateBlockWithTelemetry(ctx, tabId, blockDef, cloneJSON(portableBlock.RuntimeOpts), false)
	} else {
		block, err = CreateSubBlock(ctx, parentBlockId, blockDef)
	}
	if err != nil {
		return nil, fmt.Errorf("error creating imported block %q: %w", portableBlock.Key, err)
	}

	if len(portableBlock.Stickers) > 0 || portableBlock.RuntimeOpts != nil {
		block.RuntimeOpts = cloneJSON(portableBlock.RuntimeOpts)
		block.Stickers = cloneJSON(portableBlock.Stickers)
		if err := wstore.DBUpdate(ctx, block); err != nil {
			return nil, fmt.Errorf("error updating imported block %q: %w", portableBlock.Key, err)
		}
	}

	for idx := range portableBlock.SubBlocks {
		if _, err := importPortableBlock(ctx, tabId, block.OID, &portableBlock.SubBlocks[idx]); err != nil {
			return nil, err
		}
	}
	return block, nil
}

func importPortableLayout(node *PortableWorkspaceLayout, blockIdByKey map[string]string, focusedBlockKey string, magnifiedBlockKey string) (*layoutNodeImport, []waveobj.LeafOrderEntry, string, string, error) {
	if node == nil {
		return nil, nil, "", "", fmt.Errorf("layout is nil")
	}

	leafOrder := make([]waveobj.LeafOrderEntry, 0)
	var focusedNodeId string
	var magnifiedNodeId string

	var buildNode func(cur *PortableWorkspaceLayout) (*layoutNodeImport, error)
	buildNode = func(cur *PortableWorkspaceLayout) (*layoutNodeImport, error) {
		newNode := &layoutNodeImport{
			ID:            uuid.NewString(),
			FlexDirection: cur.FlexDirection,
			Size:          cur.Size,
		}
		if cur.BlockKey != "" {
			blockId, ok := blockIdByKey[cur.BlockKey]
			if !ok {
				return nil, fmt.Errorf("layout references unknown block key %q", cur.BlockKey)
			}
			newNode.Data = &layoutNodeData{BlockId: blockId}
			leafOrder = append(leafOrder, waveobj.LeafOrderEntry{NodeId: newNode.ID, BlockId: blockId})
			if cur.BlockKey == focusedBlockKey {
				focusedNodeId = newNode.ID
			}
			if cur.BlockKey == magnifiedBlockKey {
				magnifiedNodeId = newNode.ID
			}
			return newNode, nil
		}
		if len(cur.Children) == 0 {
			return nil, fmt.Errorf("layout group node has no children")
		}
		newNode.Children = make([]*layoutNodeImport, 0, len(cur.Children))
		for idx := range cur.Children {
			childNode, err := buildNode(&cur.Children[idx])
			if err != nil {
				return nil, err
			}
			newNode.Children = append(newNode.Children, childNode)
		}
		return newNode, nil
	}

	rootNode, err := buildNode(node)
	if err != nil {
		return nil, nil, "", "", err
	}
	return rootNode, leafOrder, focusedNodeId, magnifiedNodeId, nil
}

func cloneJSON[T any](val T) T {
	var zero T
	barr, err := json.Marshal(val)
	if err != nil || string(barr) == "null" {
		return zero
	}
	var cloned T
	if err := json.Unmarshal(barr, &cloned); err != nil {
		return zero
	}
	return cloned
}

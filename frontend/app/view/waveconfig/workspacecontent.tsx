// Copyright 2026, Command Line Inc.
// SPDX-License-Identifier: Apache-2.0

import { CopyButton } from "@/app/element/copybutton";
import type { WaveConfigViewModel } from "@/app/view/waveconfig/waveconfig-model";
import { cn, makeIconClass } from "@/util/util";
import { useAtomValue } from "jotai";
import { memo } from "react";

export type WorkspaceConfigEntry = {
    workspaceId: string;
    name: string;
    icon: string;
    color: string;
};

type WorkspaceContentProps = {
    model: WaveConfigViewModel;
};

export const WorkspaceContent = memo(({ model }: WorkspaceContentProps) => {
    const workspaceEntries = useAtomValue(model.workspaceEntriesAtom);
    const selectedWorkspaceId = useAtomValue(model.selectedWorkspaceIdAtom);
    const exportJson = useAtomValue(model.workspaceExportJsonAtom);
    const importJson = useAtomValue(model.workspaceImportJsonAtom);
    const importName = useAtomValue(model.workspaceImportNameAtom);
    const isBusy = useAtomValue(model.workspaceBusyAtom);

    return (
        <div className="flex h-full min-h-0">
            <div className="w-60 shrink-0 border-r border-border overflow-y-auto">
                <div className="px-4 py-3 border-b border-border">
                    <div className="text-sm font-semibold text-primary">Saved Workspaces</div>
                    <div className="text-xs text-secondary mt-1">Export one workspace at a time.</div>
                </div>
                {workspaceEntries.length === 0 ? (
                    <div className="px-4 py-4 text-sm text-secondary">No saved workspaces found.</div>
                ) : (
                    workspaceEntries.map((entry) => (
                        <button
                            key={entry.workspaceId}
                            className={cn(
                                "w-full text-left px-4 py-3 border-b border-border cursor-pointer transition-colors",
                                selectedWorkspaceId === entry.workspaceId
                                    ? "bg-accentbg text-primary"
                                    : "hover:bg-secondary/50"
                            )}
                            onClick={() => void model.exportWorkspace(entry.workspaceId)}
                        >
                            <div className="flex items-center gap-2 overflow-hidden">
                                {entry.icon ? (
                                    <i
                                        className={makeIconClass(entry.icon, false)}
                                        style={entry.color ? { color: entry.color } : undefined}
                                    />
                                ) : (
                                    <i className="fa-sharp fa-solid fa-window-maximize text-secondary" />
                                )}
                                <span className="truncate">{entry.name || "Untitled Workspace"}</span>
                            </div>
                        </button>
                    ))
                )}
            </div>

            <div className="flex-1 min-w-0 overflow-y-auto p-5 space-y-6">
                <section className="space-y-3">
                    <div className="flex items-center justify-between gap-3">
                        <div>
                            <div className="text-base font-semibold text-primary">Export</div>
                            <div className="text-sm text-secondary">
                                Copy the JSON for one workspace and reuse it as a template later.
                            </div>
                        </div>
                        <div className="flex items-center gap-2">
                            <button
                                className="px-3 py-1.5 rounded bg-secondary/60 hover:bg-secondary/80 transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
                                onClick={() => selectedWorkspaceId && void model.exportWorkspace(selectedWorkspaceId)}
                                disabled={!selectedWorkspaceId || isBusy}
                            >
                                Refresh
                            </button>
                            <CopyButton
                                title="Copy workspace JSON"
                                className={cn({ "opacity-50 pointer-events-none": exportJson.trim() === "" })}
                                onClick={() => {
                                    if (exportJson.trim() !== "") {
                                        void navigator.clipboard.writeText(exportJson);
                                    }
                                }}
                            />
                        </div>
                    </div>
                    <textarea
                        className="w-full min-h-[280px] rounded-lg border border-border bg-panel px-4 py-3 font-mono text-sm text-primary focus:outline-none focus:ring-2 focus:ring-accent"
                        readOnly
                        value={exportJson}
                        placeholder="Select a workspace to export its JSON."
                    />
                </section>

                <section className="space-y-3">
                    <div>
                        <div className="text-base font-semibold text-primary">Import</div>
                        <div className="text-sm text-secondary">
                            Paste exported workspace JSON, choose a new workspace name, and create a fresh copy.
                        </div>
                    </div>
                    <input
                        type="text"
                        className="w-full rounded-lg border border-border bg-panel px-4 py-2 text-sm text-primary focus:outline-none focus:ring-2 focus:ring-accent"
                        value={importName}
                        onChange={(e) => model.setWorkspaceImportName(e.target.value)}
                        placeholder="New workspace name"
                        disabled={isBusy}
                    />
                    <textarea
                        className="w-full min-h-[320px] rounded-lg border border-border bg-panel px-4 py-3 font-mono text-sm text-primary focus:outline-none focus:ring-2 focus:ring-accent"
                        value={importJson}
                        onChange={(e) => model.setWorkspaceImportJson(e.target.value)}
                        placeholder={'{\n  "schemaVersion": 1,\n  "tabs": []\n}'}
                        disabled={isBusy}
                    />
                    <div className="flex justify-end">
                        <button
                            className="px-4 py-2 rounded bg-accent/80 text-primary hover:bg-accent transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
                            onClick={() => void model.importWorkspaceJson()}
                            disabled={isBusy || importName.trim() === "" || importJson.trim() === ""}
                        >
                            {isBusy ? "Working..." : "Create Workspace from JSON"}
                        </button>
                    </div>
                </section>
            </div>
        </div>
    );
});

WorkspaceContent.displayName = "WorkspaceContent";

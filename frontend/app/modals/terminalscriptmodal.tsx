// Copyright 2026, Command Line Inc.
// SPDX-License-Identifier: Apache-2.0

import { Button } from "@/app/element/button";
import { MultiLineInput } from "@/app/element/multilineinput";
import { modalsModel } from "@/app/store/modalmodel";
import { RpcApi } from "@/app/store/wshclientapi";
import { TabRpcClient } from "@/app/store/wshrpcutil";
import { Modal } from "@/app/modals/modal";
import { fireAndForget } from "@/util/util";
import { useMemo, useRef, useState } from "react";

const TerminalScriptMetaKey = "term:initscript.bash";

type TerminalScriptModalProps = {
    blockId: string;
    initialScript?: string | null;
};

function TerminalScriptModal({ blockId, initialScript }: TerminalScriptModalProps) {
    const [script, setScript] = useState(initialScript ?? "");
    const textAreaRef = useRef<HTMLTextAreaElement>(null);
    const hasExistingScript = useMemo(() => (initialScript?.trim() ?? "") !== "", [initialScript]);

    const closeModal = () => {
        modalsModel.popModal();
    };

    const persistScript = (value: string | null) => {
        fireAndForget(async () => {
            await RpcApi.SetMetaCommand(TabRpcClient, {
                oref: `block:${blockId}` as ORef,
                meta: { [TerminalScriptMetaKey]: value } as MetaType,
            });
            closeModal();
        });
    };

    const handleSave = () => {
        const trimmedScript = script.trim();
        persistScript(trimmedScript === "" ? null : script);
    };

    const handleClear = () => {
        persistScript(null);
    };

    return (
        <Modal
            className="pt-6 pb-4 px-5"
            onOk={handleSave}
            onCancel={closeModal}
            onClose={closeModal}
            okLabel="Save"
            cancelLabel="Cancel"
        >
            <div className="mx-4 mb-4 max-w-[720px]">
                <div className="pb-2.5">
                    <h2 className="text-lg font-semibold text-primary">Terminal Script</h2>
                    <p className="mt-2 text-sm text-secondary">
                        This bash script runs after the terminal connects and after the widget&apos;s initial command,
                        if one is configured. Changes apply on the next terminal start or restart.
                    </p>
                </div>
                <MultiLineInput
                    ref={textAreaRef}
                    value={script}
                    onChange={(e) => setScript(e.target.value)}
                    className="w-full min-h-[220px] rounded-md border border-border bg-panel px-4 py-3 font-mono text-sm text-primary focus:ring-2 focus:ring-accent focus:outline-none"
                    placeholder={"ls"}
                    autoFocus={true}
                    rows={10}
                    maxRows={24}
                />
                <p className="mt-3 text-sm text-secondary">
                    Tip: if a command depends on your shell setup, try{" "}
                    <code className="font-mono text-xs">source ~/.bashrc &gt;/dev/null 2&gt;&amp;1 &amp;&amp; codex</code>.
                </p>
                {hasExistingScript && (
                    <div className="mt-4 flex justify-start">
                        <Button className="grey outline" onClick={handleClear}>
                            Clear
                        </Button>
                    </div>
                )}
            </div>
        </Modal>
    );
}

TerminalScriptModal.displayName = "TerminalScriptModal";

export { TerminalScriptModal };

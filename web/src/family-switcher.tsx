import { useId, useRef } from "react";
import { Check, ChevronDown, House, X } from "lucide-react";
import type { Family } from "./main";

type Props = {
  home: boolean;
  families: Family[];
  current?: Family;
  onChange: (id: string) => void;
};

function familyName(family: Family) {
  return family.Name?.trim() || "未命名家庭";
}

export function FamilySwitcher({ home, families, current, onChange }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const title = useId();
  const selected = useRef<HTMLButtonElement>(null);
  const name = current ? familyName(current) : "请选择家庭";

  function open() {
    const panel = dialog.current;
    if (!panel) return;
    panel.showModal();
    selected.current?.focus();
    selected.current?.scrollIntoView({ block: "nearest" });
  }

  const trigger = (
    <button
      type="button"
      className="familyTrigger"
      aria-label={current ? "切换家庭，当前为" + name : name}
      aria-haspopup="dialog"
      data-family={current?.ID ?? ""}
      onClick={open}
    >
      <span>{name}</span>
      <ChevronDown aria-hidden="true" />
    </button>
  );
  return (
    <>
      {home ? <h1>{trigger}</h1> : trigger}
      <dialog
        className="familyDialog"
        aria-labelledby={title}
        ref={dialog}
        onClick={(event) => {
          if (event.target === event.currentTarget) dialog.current?.close();
        }}
      >
        <div className="familyPanel">
          <div className="familyHeading">
            <h2 id={title}>切换家庭</h2>
            <button
              type="button"
              aria-label="关闭家庭选择"
              onClick={() => dialog.current?.close()}
            >
              <X />
            </button>
          </div>
          <div className="familyList">
            {families.map((family) => {
              const active = family.ID === current?.ID;
              const count = family.Devices?.length ?? 0;
              return (
                <button
                  type="button"
                  key={family.ID}
                  ref={active ? selected : undefined}
                  data-family={family.ID}
                  aria-pressed={active}
                  onClick={() => {
                    dialog.current?.close();
                    if (!active) onChange(family.ID);
                  }}
                >
                  <span className="familyIcon">
                    <House aria-hidden="true" />
                  </span>
                  <span className="familyInfo">
                    <strong>{familyName(family)}</strong>
                    <small>
                      {count ? count + " 台设备" : "暂无设备"} ·{" "}
                      {family.Pets?.length ?? 0} 只宠物
                    </small>
                  </span>
                  {active && (
                    <Check className="familyCheck" aria-hidden="true" />
                  )}
                </button>
              );
            })}
          </div>
        </div>
      </dialog>
    </>
  );
}

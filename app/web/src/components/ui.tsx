import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode, SelectHTMLAttributes } from "react";
import { Loader2, X } from "lucide-react";

import { useIsDesktop } from "@/lib/useMediaQuery";

type BtnVariant = "primary" | "ghost" | "quiet";

const BTN_BASE =
  "inline-flex items-center justify-center gap-2 rounded-md px-4 py-[11px] text-[15px] font-[540] leading-none cursor-pointer transition active:scale-[.985] disabled:opacity-45 disabled:cursor-not-allowed";
const BTN_VARIANT: Record<BtnVariant, string> = {
  primary: "bg-accent text-accent-ink shadow-sm hover:brightness-[1.04]",
  ghost: "bg-surface text-text border border-border-strong hover:bg-surface-2",
  quiet: "bg-transparent text-muted hover:bg-surface-2",
};

export function Button({
  variant = "primary",
  className = "",
  children,
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: BtnVariant }) {
  return (
    <button className={`${BTN_BASE} ${BTN_VARIANT[variant]} ${className}`} {...rest}>
      {children}
    </button>
  );
}

export function Card({ className = "", children }: { className?: string; children: ReactNode }) {
  return <div className={`bg-surface border border-border rounded-lg shadow-sm ${className}`}>{children}</div>;
}

const FIELD = "w-full text-[15px] text-text bg-surface border border-border-strong rounded-md px-[13px] py-[11px] transition placeholder:text-faint focus:outline-none focus:border-accent focus:ring-[3px] focus:ring-accent-soft";

export function Field({ className = "", ...rest }: InputHTMLAttributes<HTMLInputElement>) {
  return <input className={`${FIELD} ${className}`} {...rest} />;
}

export function Select({ className = "", children, ...rest }: SelectHTMLAttributes<HTMLSelectElement>) {
  return <select className={`${FIELD} ${className}`} {...rest}>{children}</select>;
}

export function Spinner({ size = 18 }: { size?: number }) {
  return <Loader2 size={size} className="animate-spin text-faint" />;
}

export function Centered({ children }: { children: ReactNode }) {
  return <div className="grid place-items-center px-4 py-12 text-faint">{children}</div>;
}

export function EmptyState({ icon, title, body, action }: { icon?: ReactNode; title: string; body?: string; action?: ReactNode }) {
  return (
    <div className="grid place-items-center gap-1.5 px-6 py-14 text-center animate-[floc-fade_.25s_ease]">
      {icon && <div className="mb-1 text-faint">{icon}</div>}
      <div className="text-[17px] font-semibold text-text">{title}</div>
      {body && <div className="max-w-[320px] text-sm text-muted">{body}</div>}
      {action && <div className="mt-3">{action}</div>}
    </div>
  );
}

export function Sheet({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  return (
    <div
      onClick={onClose}
      className="fixed inset-0 z-[60] flex items-end justify-center bg-overlay animate-[floc-fade_.25s_ease]"
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-[520px] max-h-[86vh] overflow-y-auto bg-surface border border-border rounded-t-[24px] shadow-lg animate-[floc-sheet-up_.3s_cubic-bezier(.22,.9,.3,1)] [&::-webkit-scrollbar]:w-0"
      >
        <div className="sticky top-0 z-10 flex items-center justify-between bg-surface px-5 pt-[18px] pb-3">
          <h2 className="m-0 text-lg font-[640]">{title}</h2>
          <button
            onClick={onClose}
            className="grid size-8 place-items-center rounded-full bg-surface-2 text-muted active:scale-95"
          >
            <X size={18} />
          </button>
        </div>
        <div className="px-5 pb-6">{children}</div>
      </div>
    </div>
  );
}

// Panneau master-detail : drawer ancré à droite sur desktop (slide-r), bottom-sheet
// sur mobile (slide-up). En-tête collant + corps défilant + pied optionnel collant.
export function SidePanel({
  title,
  onClose,
  children,
  footer,
  headerExtra,
}: {
  title: ReactNode;
  onClose: () => void;
  children: ReactNode;
  footer?: ReactNode;
  headerExtra?: ReactNode;
}) {
  const desktop = useIsDesktop();
  const panel = desktop
    ? "fixed inset-y-0 right-0 z-[61] flex w-[440px] flex-col border-l border-border bg-bg shadow-lg animate-[floc-slide-r_.26s_cubic-bezier(.22,.9,.3,1)]"
    : "fixed inset-x-0 bottom-0 z-[61] flex max-h-[88vh] flex-col rounded-t-[24px] border border-border bg-bg shadow-lg animate-[floc-sheet-up_.3s_cubic-bezier(.22,.9,.3,1)]";
  return (
    <div onClick={onClose} className="fixed inset-0 z-[60] bg-overlay animate-[floc-fade_.25s_ease]">
      <div onClick={(e) => e.stopPropagation()} className={panel}>
        <div className="flex shrink-0 items-center gap-2.5 border-b border-border px-5 py-3.5">
          <h2 className="m-0 min-w-0 flex-1 truncate text-[15px] font-[620]">{title}</h2>
          {headerExtra}
          <button
            onClick={onClose}
            className="grid size-[34px] place-items-center rounded-[9px] border border-border bg-surface text-muted active:scale-95"
            aria-label="Fermer"
          >
            <X size={17} />
          </button>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto px-5 py-4 [&::-webkit-scrollbar]:w-0">{children}</div>
        {footer && <div className="shrink-0 border-t border-border bg-surface px-5 py-3.5">{footer}</div>}
      </div>
    </div>
  );
}

export function Toggle({ on, onClick }: { on: boolean; onClick: () => void }) {
  return (
    <button
      onClick={onClick}
      aria-pressed={on}
      className={`relative h-[25px] w-[42px] shrink-0 rounded-full transition-colors ${on ? "bg-accent" : "bg-border-strong"}`}
    >
      <span
        className="absolute top-[2.5px] size-5 rounded-full bg-white shadow-[0_1px_3px_rgba(0,0,0,.25)] transition-[left] duration-200 ease-[cubic-bezier(.3,1.4,.5,1)]"
        style={{ left: on ? 20 : 2.5 }}
      />
    </button>
  );
}

export function Toast({ msg }: { msg: string | null }) {
  if (!msg) return null;
  return (
    <div className="fixed inset-x-0 bottom-[92px] z-[70] flex justify-center pointer-events-none animate-[floc-fade-up_.34s_cubic-bezier(.22,.9,.3,1)_both]">
      <div className="inline-flex items-center gap-2 rounded-full bg-text px-4 py-[11px] text-[13.5px] font-[540] text-bg shadow-lg">
        {msg}
      </div>
    </div>
  );
}

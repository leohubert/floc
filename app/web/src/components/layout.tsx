import type { ReactNode } from "react";

export function PageHeader({ title, subtitle, action }: { title: string; subtitle?: string; action?: ReactNode }) {
  return (
    <header className="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h1 className="m-0 text-[26px] font-[680] tracking-[-0.02em]">{title}</h1>
        {subtitle && <p className="mt-0.5 text-sm text-muted">{subtitle}</p>}
      </div>
      {action}
    </header>
  );
}

export function SectionHeader({ icon, title, count, trailing }: { icon?: ReactNode; title: string; count?: number; trailing?: ReactNode }) {
  return (
    <div className="flex items-center gap-2">
      {icon && <span className="inline-flex text-muted">{icon}</span>}
      <h2 className="m-0 text-[15px] font-[620]">{title}</h2>
      {count != null && <span className="tabular-nums text-[13px] text-faint">{count}</span>}
      {trailing && <span className="ml-auto">{trailing}</span>}
    </div>
  );
}

// Carte-liste : séparateurs entre lignes via variant arbitraire (pas de classe CSS custom).
export function ListCard({ children }: { children: ReactNode }) {
  return (
    <div className="overflow-hidden rounded-lg border border-border bg-surface shadow-sm [&>*+*]:border-t [&>*+*]:border-border">
      {children}
    </div>
  );
}

// Champ de formulaire étiqueté (partagé par les formulaires : ajout, cave…).
export function Labeled({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="flex flex-col gap-[5px]">
      <span className="text-xs font-[540] text-muted">{label}</span>
      {children}
    </label>
  );
}

export function ListRow({ onClick, children }: { onClick?: () => void; children: ReactNode }) {
  return (
    <div
      onClick={onClick}
      className={`flex items-center gap-3 px-[14px] py-3 ${onClick ? "cursor-pointer transition-transform active:scale-[.99]" : ""}`}
    >
      {children}
    </div>
  );
}

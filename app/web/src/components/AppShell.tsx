import type { ReactNode } from "react";
import { NavLink, useLocation, useNavigate } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { Bell, Gauge, Grid3x3, Plus, Search, User, Wine } from "lucide-react";

import { syncClient } from "@/lib/connect";
import { useCurrentUser } from "@/lib/auth";
import { useIsDesktop } from "@/lib/useMediaQuery";
import { Button } from "@/components/ui";

interface NavItem {
  to: string;
  label: string;
  icon: typeof Gauge;
}

const NAV: NavItem[] = [
  { to: "/", label: "Cave", icon: Gauge },
  { to: "/plan", label: "Plan", icon: Grid3x3 },
  { to: "/cellier", label: "Cellier", icon: Search },
  { to: "/alertes", label: "Alertes", icon: Bell },
  { to: "/compte", label: "Compte", icon: User },
];

export function AppShell({ children, onAdd }: { children: ReactNode; onAdd: () => void }) {
  return useIsDesktop() ? <DesktopShell onAdd={onAdd}>{children}</DesktopShell> : <MobileShell onAdd={onAdd}>{children}</MobileShell>;
}

function DesktopShell({ children, onAdd }: { children: ReactNode; onAdd: () => void }) {
  return (
    <div className="flex min-h-screen">
      <aside className="sticky top-0 flex h-screen w-[244px] shrink-0 flex-col gap-1 border-r border-border bg-surface px-[14px] py-5">
        <div className="flex items-center gap-2.5 px-2 pb-[18px] pt-1">
          <span className="grid size-[30px] shrink-0 place-items-center rounded-[9px] bg-accent text-accent-ink">
            <Wine size={18} strokeWidth={2.2} />
          </span>
          <div>
            <div className="text-[17px] font-bold tracking-[-0.03em] leading-none">Floc</div>
            <div className="mt-0.5 text-[10.5px] text-faint">cave intelligente</div>
          </div>
        </div>
        <Button onClick={onAdd} className="mb-[18px] justify-start">
          <Plus size={18} strokeWidth={2.2} /> Ajouter une bouteille
        </Button>
        {NAV.map((n) => (
          <SideLink key={n.to} {...n} />
        ))}
        <SidebarFooter />
      </aside>
      <main className="h-screen min-w-0 flex-1 overflow-y-auto [&::-webkit-scrollbar]:w-0">
        <div className="mx-auto max-w-[1080px] px-8 pb-16 pt-7">{children}</div>
      </main>
    </div>
  );
}

// Pied de sidebar : utilisateur courant + état réel de synchronisation du dataset.
function SidebarFooter() {
  const me = useCurrentUser().data;
  const { data, isError } = useQuery({
    queryKey: ["dataset-status"],
    queryFn: () => syncClient.getDatasetStatus({}),
    staleTime: 60_000,
  });
  const st = data?.status;
  const updateAvailable = !!st?.latestVersion && st.latestVersion !== st.installedVersion;
  const sync = isError
    ? { color: "--text-faint", label: "Hors ligne" }
    : !st?.installedVersion
      ? { color: "--st-soon", label: "Catalogue absent" }
      : updateAvailable
        ? { color: "--st-soon", label: "Mise à jour dispo" }
        : { color: "--st-now", label: "Synchronisé" };
  return (
    <div className="mt-auto flex items-center gap-2.5 border-t border-border pt-3.5">
      <span className="grid size-8 shrink-0 place-items-center rounded-full bg-surface-3 text-[13px] font-semibold">{(me?.name?.[0] || "?").toUpperCase()}</span>
      <div className="min-w-0">
        <div className="truncate text-[13px] font-[560]">{me?.name || "—"}</div>
        <div className="flex items-center gap-1.5 text-[11px]" style={{ color: `var(${sync.color})` }}>
          <span className="size-1.5 rounded-full" style={{ background: `var(${sync.color})` }} />
          {sync.label}
        </div>
      </div>
    </div>
  );
}

function SideLink({ to, label, icon: Icon }: NavItem) {
  const active = useLocation().pathname === to;
  return (
    <NavLink
      to={to}
      className={`flex items-center gap-[11px] rounded-md px-3 py-2.5 text-[14.5px] no-underline transition active:scale-[.99] ${active ? "bg-surface-2 font-semibold text-text" : "font-[520] text-muted"}`}
    >
      <Icon size={19} strokeWidth={active ? 2.1 : 1.8} className={active ? "text-accent" : "text-faint"} />
      {label}
    </NavLink>
  );
}

function MobileShell({ children, onAdd }: { children: ReactNode; onAdd: () => void }) {
  const navigate = useNavigate();
  const { pathname } = useLocation();
  return (
    <div className="relative min-h-screen">
      <main className="mx-auto max-w-[560px] px-4 pb-[110px] pt-5">{children}</main>
      <div className="pointer-events-none fixed inset-x-0 bottom-0 z-30 px-4 pb-[18px] pt-2 [background:linear-gradient(transparent,var(--color-bg)_34%)]">
        <div className="pointer-events-auto mx-auto flex h-[60px] max-w-[520px] items-center justify-around rounded-[22px] border border-border px-2 shadow-md backdrop-blur-[18px] backdrop-saturate-150 [background:color-mix(in_oklch,var(--color-surface)_86%,transparent)]">
          <Tab to="/" label="Cave" icon={Gauge} pathname={pathname} navigate={navigate} />
          <Tab to="/plan" label="Plan" icon={Grid3x3} pathname={pathname} navigate={navigate} />
          <button onClick={onAdd} className="-mt-1 grid size-12 place-items-center rounded-2xl bg-accent text-accent-ink shadow-md active:scale-95">
            <Plus size={24} strokeWidth={2.4} />
          </button>
          <Tab to="/cellier" label="Cellier" icon={Search} pathname={pathname} navigate={navigate} />
          <Tab to="/alertes" label="Alertes" icon={Bell} pathname={pathname} navigate={navigate} />
          <Tab to="/compte" label="Compte" icon={User} pathname={pathname} navigate={navigate} />
        </div>
      </div>
    </div>
  );
}

function Tab({ to, label, icon: Icon, pathname, navigate }: NavItem & { pathname: string; navigate: (to: string) => void }) {
  const active = pathname === to;
  return (
    <button
      onClick={() => navigate(to)}
      className={`flex w-14 flex-col items-center gap-[3px] px-1.5 py-1.5 ${active ? "text-accent" : "text-faint"}`}
    >
      <Icon size={22} strokeWidth={active ? 2.2 : 1.8} />
      <span className={`text-[10.5px] ${active ? "font-semibold" : "font-medium"}`}>{label}</span>
    </button>
  );
}

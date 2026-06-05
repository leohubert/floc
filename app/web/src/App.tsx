import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { BrowserRouter, Route, Routes } from "react-router-dom";

import { QueryProvider } from "@/lib/query";
import { useCurrentUser, useSetupStatus } from "@/lib/auth";
import { AppShell } from "@/components/AppShell";
import { Spinner, Toast } from "@/components/ui";
import { Dashboard } from "@/screens/Dashboard";
import { CavePlan } from "@/screens/CavePlan";
import { Cellier } from "@/screens/Cellier";
import { BottleDetail } from "@/screens/BottleDetail";
import { AddFlow } from "@/screens/AddFlow";
import { Alertes } from "@/screens/Alertes";
import { Compte } from "@/screens/Compte";
import { Login, Setup } from "@/screens/Auth";

const TODAY = new Date().getFullYear();

type Theme = "light" | "dark";

function initialTheme(): Theme {
  const saved = localStorage.getItem("floc-theme");
  if (saved === "light" || saved === "dark") return saved;
  return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

export function App() {
  const [theme, setTheme] = useState<Theme>(initialTheme);

  useEffect(() => {
    document.documentElement.setAttribute("data-theme", theme);
    localStorage.setItem("floc-theme", theme);
  }, [theme]);

  return (
    <QueryProvider>
      <BrowserRouter>
        <Gate>
          <AuthedApp theme={theme} setTheme={setTheme} />
        </Gate>
      </BrowserRouter>
    </QueryProvider>
  );
}

function FullScreen({ children }: { children: ReactNode }) {
  return <div className="grid min-h-screen place-items-center bg-bg px-4 text-faint">{children}</div>;
}

// Porte d'authentification : aucun compte → Setup ; pas de session → Login ; sinon l'app.
function Gate({ children }: { children: ReactNode }) {
  const setup = useSetupStatus();
  const me = useCurrentUser(!!setup.data && !setup.data.needsSetup);

  if (setup.isError) return <FullScreen>Backend injoignable. Lancez le serveur Floc (:8080).</FullScreen>;
  if (setup.isLoading || !setup.data) return <FullScreen><Spinner size={24} /></FullScreen>;
  if (setup.data.needsSetup) return <Setup />;
  if (me.isLoading) return <FullScreen><Spinner size={24} /></FullScreen>;
  if (!me.data) return <Login />;
  return <>{children}</>;
}

function AuthedApp({ theme, setTheme }: { theme: Theme; setTheme: (t: Theme) => void }) {
  const [toast, setToast] = useState<string | null>(null);
  const [openId, setOpenId] = useState<string | null>(null);
  const [adding, setAdding] = useState(false);

  const showToast = (m: string) => { setToast(m); setTimeout(() => setToast(null), 2600); };

  return (
    <>
      <AppShell onAdd={() => setAdding(true)}>
        <Routes>
          <Route path="/" element={<Dashboard onOpen={setOpenId} onAdd={() => setAdding(true)} />} />
          <Route path="/plan" element={<CavePlan onOpen={setOpenId} />} />
          <Route path="/cellier" element={<Cellier onOpen={setOpenId} />} />
          <Route path="/alertes" element={<Alertes onOpen={setOpenId} />} />
          <Route path="/compte" element={<Compte theme={theme} setTheme={setTheme} />} />
          <Route path="*" element={<Dashboard onOpen={setOpenId} onAdd={() => setAdding(true)} />} />
        </Routes>
      </AppShell>

      {openId && <BottleDetail bottleId={openId} today={TODAY} onClose={() => setOpenId(null)} />}
      {adding && <AddFlow onClose={() => setAdding(false)} onDone={showToast} />}
      <Toast msg={toast} />
    </>
  );
}

import { useEffect, useState } from "react";
import { NavLink, Navigate, Route, Routes, useParams } from "react-router-dom";
import { ChevronDown } from "lucide-react";
import { docSections, getDoc } from "../lib/docs-content";

export function Docs() {
  return (
    <Routes>
      <Route index element={<Navigate to="overview" replace />} />
      <Route path=":docId" element={<DocsShell />} />
    </Routes>
  );
}

function DocsNav({ onNavigate }: { onNavigate?: () => void }) {
  return (
    <>
      {docSections.map((section) => (
        <div key={section.title} className="mb-5">
          <div className="mb-1.5 px-2 font-mono text-[10px] uppercase tracking-[0.12em] text-muted">
            {section.title}
          </div>
          <ul className="space-y-0.5">
            {section.items.map((item) => (
              <li key={item.id}>
                <NavLink
                  to={`/docs/${item.id}`}
                  onClick={onNavigate}
                  className={({ isActive }) =>
                    [
                      "block rounded-[5px] px-2 py-1.5 text-[13px] no-underline",
                      isActive ? "bg-canvas font-medium text-ink" : "text-muted hover:text-ink",
                    ].join(" ")
                  }
                >
                  {item.title}
                </NavLink>
              </li>
            ))}
          </ul>
        </div>
      ))}
      <div className="mb-2">
        <div className="mb-1.5 px-2 font-mono text-[10px] uppercase tracking-[0.12em] text-muted">
          API Reference
        </div>
        <NavLink
          to="/api"
          onClick={onNavigate}
          className="block rounded-[5px] px-2 py-1.5 text-[13px] text-muted no-underline hover:text-ink"
        >
          Endpoint reference
        </NavLink>
      </div>
    </>
  );
}

function DocsShell() {
  const { docId } = useParams();
  const doc = getDoc(docId ?? "overview");
  const [menuOpen, setMenuOpen] = useState(false);

  useEffect(() => {
    setMenuOpen(false);
  }, [docId]);

  return (
    <div className="mx-auto grid max-w-6xl grid-cols-1 gap-0 lg:grid-cols-[240px_minmax(0,1fr)]">
      {/* Mobile collapsible docs menu */}
      <div className="border-b border-hairline bg-surface px-4 py-3 lg:hidden">
        <button
          type="button"
          onClick={() => setMenuOpen((o) => !o)}
          className="flex w-full items-center justify-between rounded-[5px] border border-hairline bg-canvas px-3 py-2.5 text-left text-[13px] font-medium"
          aria-expanded={menuOpen}
        >
          <span>
            Docs menu
            <span className="ml-2 font-normal text-muted">· {doc.title}</span>
          </span>
          <ChevronDown
            className={["h-4 w-4 text-muted transition-transform", menuOpen ? "rotate-180" : ""].join(
              " ",
            )}
          />
        </button>
        {menuOpen && (
          <div className="mt-3 max-h-[60vh] overflow-y-auto px-1 pb-1">
            <DocsNav onNavigate={() => setMenuOpen(false)} />
          </div>
        )}
      </div>

      {/* Desktop sidebar */}
      <aside className="hidden min-w-0 border-hairline bg-surface lg:block lg:min-h-[calc(100vh-3.5rem)] lg:border-r">
        <div className="sticky top-14 max-h-[calc(100vh-3.5rem)] overflow-y-auto px-3 py-6">
          <DocsNav />
        </div>
      </aside>

      <article className="min-w-0 px-4 py-8 sm:px-8 lg:px-10 lg:py-10">
        <p className="font-mono text-[11px] uppercase tracking-[0.12em] text-muted">{doc.section}</p>
        <h1 className="mt-2 text-[1.85rem] font-semibold tracking-tight">{doc.title}</h1>
        <p className="mt-3 max-w-2xl text-[15px] leading-relaxed text-muted">{doc.lede}</p>
        <div className="mt-8 max-w-2xl space-y-6 text-[14px] leading-relaxed text-ink">{doc.body}</div>
      </article>
    </div>
  );
}

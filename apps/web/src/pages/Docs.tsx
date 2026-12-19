import { NavLink, Navigate, Route, Routes, useParams } from "react-router-dom";
import { docSections, getDoc } from "../lib/docs-content";

export function Docs() {
  return (
    <Routes>
      <Route index element={<Navigate to="overview" replace />} />
      <Route path=":docId" element={<DocsShell />} />
    </Routes>
  );
}

function DocsShell() {
  const { docId } = useParams();
  const doc = getDoc(docId ?? "overview");

  return (
    <div className="mx-auto grid max-w-6xl grid-cols-1 gap-0 lg:grid-cols-[240px_minmax(0,1fr)]">
      <aside className="min-w-0 border-b border-hairline bg-surface lg:min-h-[calc(100vh-3.5rem)] lg:border-b-0 lg:border-r">
        <div className="sticky top-14 max-h-[calc(100vh-3.5rem)] overflow-y-auto px-3 py-4 lg:py-6">
          {docSections.map((section) => (
            <div key={section.title} className="mb-4 lg:mb-5">
              <div className="mb-1.5 px-2 font-mono text-[10px] uppercase tracking-[0.12em] text-muted">
                {section.title}
              </div>
              <ul className="flex flex-wrap gap-1 lg:block lg:space-y-0.5 lg:[&>li]:block">
                {section.items.map((item) => (
                  <li key={item.id}>
                    <NavLink
                      to={`/docs/${item.id}`}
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
          <div className="mb-2 lg:mb-5">
            <div className="mb-1.5 px-2 font-mono text-[10px] uppercase tracking-[0.12em] text-muted">
              API Reference
            </div>
            <NavLink
              to="/api"
              className="block rounded-[5px] px-2 py-1.5 text-[13px] text-muted no-underline hover:text-ink"
            >
              Endpoint reference
            </NavLink>
          </div>
        </div>
      </aside>

      <article className="min-w-0 px-4 py-10 sm:px-8 lg:px-10">
        <p className="font-mono text-[11px] uppercase tracking-[0.12em] text-muted">{doc.section}</p>
        <h1 className="mt-2 text-[1.85rem] font-semibold tracking-tight">{doc.title}</h1>
        <p className="mt-3 max-w-2xl text-[15px] leading-relaxed text-muted">{doc.lede}</p>
        <div className="mt-8 max-w-2xl space-y-6 text-[14px] leading-relaxed text-ink">{doc.body}</div>
      </article>
    </div>
  );
}

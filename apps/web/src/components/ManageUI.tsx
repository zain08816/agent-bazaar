import { useId, useState } from "react";
import type { ReactNode } from "react";

export function Field({
  label,
  name,
  initial = "",
  type = "text",
  required = false,
  hint,
  placeholder,
  readOnly = false,
  min,
  max,
  step,
  list,
  value,
  onChange,
}: {
  label: string;
  name: string;
  initial?: string | number;
  type?: string;
  required?: boolean;
  hint?: string;
  placeholder?: string;
  readOnly?: boolean;
  min?: number;
  max?: number;
  step?: string;
  list?: string;
  value?: string;
  onChange?: (value: string) => void;
}) {
  const id = useId();
  return (
    <div className="manage-field">
      <label htmlFor={id}>{label}</label>
      <input
        id={id}
        name={name}
        className="manage-input"
        type={type}
        required={required}
        readOnly={readOnly}
        placeholder={placeholder}
        min={min}
        max={max}
        step={step ?? (type === "number" ? "1" : undefined)}
        list={list}
        aria-describedby={hint ? `${id}-hint` : undefined}
        {...(value !== undefined
          ? { value, onChange: (e: React.ChangeEvent<HTMLInputElement>) => onChange?.(e.target.value) }
          : { defaultValue: initial })}
      />
      {hint && (
        <span id={`${id}-hint`} className="manage-hint">
          {hint}
        </span>
      )}
    </div>
  );
}

export function ConfirmButton({
  label,
  question,
  onConfirm,
  disabled = false,
}: {
  label: string;
  question: string;
  onConfirm: () => void;
  disabled?: boolean;
}) {
  const [asking, setAsking] = useState(false);
  if (!asking) {
    return (
      <button type="button" className="btn btn-timber" disabled={disabled} onClick={() => setAsking(true)}>
        {label}
      </button>
    );
  }
  return (
    <span className="manage-confirm" role="group" aria-label={question}>
      <span>{question}</span>
      <button
        type="button"
        className="btn btn-crimson"
        disabled={disabled}
        onClick={() => {
          setAsking(false);
          onConfirm();
        }}
      >
        Confirm {label.toLowerCase()}
      </button>
      <button type="button" className="btn btn-timber" onClick={() => setAsking(false)}>
        Cancel
      </button>
    </span>
  );
}

export function Feedback({ errors = [], notice = "" }: { errors?: string[]; notice?: string }) {
  return (
    <>
      {errors.filter(Boolean).map((e, i) => (
        <div key={i} className="manage-error" role="alert">
          {e}
        </div>
      ))}
      {notice && (
        <div className="manage-notice" role="status">
          {notice}
        </div>
      )}
    </>
  );
}

export function Section({
  title,
  description,
  actions,
  children,
}: {
  title: string;
  description?: string;
  actions?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="manage-section">
      <div className="manage-section-head">
        <div>
          <h2>{title}</h2>
          {description && <p className="manage-muted">{description}</p>}
        </div>
        {actions && <div className="manage-actions">{actions}</div>}
      </div>
      {children}
    </section>
  );
}


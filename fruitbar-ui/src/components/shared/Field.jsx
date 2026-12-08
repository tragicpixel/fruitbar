import React, { cloneElement, useEffect, useLayoutEffect, useRef, useState } from 'react';

export function FieldError({ id, error }) {
  return error ? <p id={id} className="field-error">{error}</p> : null;
}

export default function Field({ id, label, error, className, children }) {
  const description = [children.props['aria-describedby'], error && `${id}-error`].filter(Boolean).join(' ') || undefined;
  return <div className={`field ${className || ''}`}>
    <label htmlFor={id}>{label}</label>
    {cloneElement(children, { id, 'aria-invalid': error ? true : undefined, 'aria-describedby': description })}
    <FieldError id={`${id}-error`} error={error} />
  </div>;
}

export function ValidationSummary({ errors }) {
  const messages = Object.values(errors).filter(Boolean);
  return messages.length ? <p className="error" role="alert">{messages.length === 1 ? messages[0] : 'Check the highlighted fields before continuing.'}</p> : null;
}

export function useFieldErrors(record, id) {
  const [errors, setErrors] = useState({});
  const focusTarget = useRef(null);
  useEffect(() => { setErrors({}); }, [record, id]);
  // Focus after rendering the descriptions so assistive technology reads the new error.
  useLayoutEffect(() => { focusTarget.current?.focus(); focusTarget.current = null; }, [errors]);
  return {
    errors,
    clear: name => setErrors(current => { const next = { ...current }; delete next[name]; return next; }),
    clearAll: () => setErrors({}),
    check: (issues, form, fields) => {
      const names = Object.keys(issues);
      focusTarget.current = names.length ? form?.elements.namedItem(names[0]) : null;
      setErrors(current => {
        if (!fields) return issues;
        const next = { ...current };
        fields.forEach(name => { delete next[name]; });
        return { ...next, ...issues };
      });
      return names.length === 0;
    },
  };
}

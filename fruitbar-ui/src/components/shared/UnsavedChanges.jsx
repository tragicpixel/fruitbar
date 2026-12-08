import React, { createContext, useCallback, useContext, useEffect, useLayoutEffect, useMemo, useRef } from 'react';
import { useBeforeUnload, useBlocker } from 'react-router-dom';

const UnsavedChangesContext = createContext(null);
const leaveMessage = 'Leave this page? Your unsaved changes will be discarded.';

export function UnsavedChangesProvider({ children }) {
  const drafts = useRef(new Set());
  const register = useCallback(draft => {
    drafts.current.add(draft);
    return () => drafts.current.delete(draft);
  }, []);
  const hasChanges = useCallback(() => [...drafts.current].some(draft => draft.current.dirty), []);
  const confirmDiscard = useCallback((message = leaveMessage) => {
    const warnings = [...drafts.current].filter(draft => draft.current.dirty && draft.current.warning).map(draft => draft.current.warning);
    return !hasChanges() || window.confirm([message, ...warnings].join('\n\n'));
  }, [hasChanges]);
  const shouldBlock = useCallback(({ currentLocation, nextLocation }) => {
    const changesPage = currentLocation.pathname !== nextLocation.pathname || currentLocation.search !== nextLocation.search;
    return changesPage && hasChanges();
  }, [hasChanges]);
  const blocker = useBlocker(shouldBlock);

  useEffect(() => {
    if (blocker.state !== 'blocked') return;
    if (confirmDiscard()) blocker.proceed();
    else blocker.reset();
  }, [blocker, confirmDiscard]);

  useBeforeUnload(useCallback(event => {
    if (!hasChanges()) return;
    event.preventDefault();
    event.returnValue = '';
  }, [hasChanges]));

  const value = useMemo(() => ({ register, confirmDiscard }), [register, confirmDiscard]);
  return <UnsavedChangesContext.Provider value={value}>{children}</UnsavedChangesContext.Provider>;
}

export function useDiscardConfirmation() {
  const context = useContext(UnsavedChangesContext);
  if (!context) throw new Error('Unsaved changes protection requires UnsavedChangesProvider.');
  return context.confirmDiscard;
}

export function useUnsavedChanges(dirty, warning = '') {
  const context = useContext(UnsavedChangesContext);
  if (!context) throw new Error('Unsaved changes protection requires UnsavedChangesProvider.');
  const draft = useRef({ dirty, warning });
  useLayoutEffect(() => { draft.current = { dirty, warning }; });
  useLayoutEffect(() => context.register(draft), [context.register]);
  // A completed write may navigate before React commits its clean form state.
  const markClean = useCallback(() => { draft.current = { dirty: false, warning: '' }; }, []);
  return { confirmDiscard: context.confirmDiscard, markClean };
}

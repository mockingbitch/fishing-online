import { useEffect, useState } from 'react';
import { serverStatusConfig } from './config';
import { sameStatus, startServerStatusPolling, type ServerStatus } from './serverStatus';

/** Server status for React UI. Re-renders only when the status actually changes. */
export function useServerStatus(): ServerStatus {
  const [status, setStatus] = useState<ServerStatus>({ kind: 'checking' });

  useEffect(
    () =>
      startServerStatusPolling(
        (next) => setStatus((prev) => (sameStatus(prev, next) ? prev : next)),
        serverStatusConfig,
      ),
    [],
  );

  return status;
}

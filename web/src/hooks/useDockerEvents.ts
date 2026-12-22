import { useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { appQueries, containerQueries, operationQueries } from '../api/queries'
import { openStream } from '../api/socket'

// A compose up or down sends a burst of events; refetch once per burst.
const burstDelay = 300
const maxRetryDelay = 30_000

// Keeps app and container queries fresh from Docker events, so the UI does
// not poll. Mount once: each mount opens one socket.
export function useDockerEvents() {
  const queryClient = useQueryClient()

  useEffect(() => {
    let stream: ReturnType<typeof openStream>
    let burstTimer: ReturnType<typeof setTimeout> | undefined
    let retryTimer: ReturnType<typeof setTimeout> | undefined
    let retryDelay = 1_000

    const refresh = () => {
      void queryClient.invalidateQueries({ queryKey: appQueries.all() })
      void queryClient.invalidateQueries({ queryKey: containerQueries.all() })
      void queryClient.invalidateQueries({ queryKey: operationQueries.all() })
    }

    const connect = () => {
      stream = openStream('/api/events', {
        onOpen: () => {
          retryDelay = 1_000
          // Events may have been missed while disconnected.
          refresh()
        },
        onMessage: () => {
          clearTimeout(burstTimer)
          burstTimer = setTimeout(refresh, burstDelay)
        },
        onEnd: () => {
          retryTimer = setTimeout(connect, retryDelay)
          retryDelay = Math.min(retryDelay * 2, maxRetryDelay)
        },
      })
    }

    connect()
    return () => {
      clearTimeout(burstTimer)
      clearTimeout(retryTimer)
      stream.close()
    }
  }, [queryClient])
}

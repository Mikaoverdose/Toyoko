import { useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { appQueries, containerQueries } from '../api/queries'

// A compose up or down sends a burst of events; refetch once per burst.
const burstDelay = 300
const maxRetryDelay = 30_000

// Keeps app and container queries fresh from Docker events, so the UI does
// not poll. Mount once: each mount opens one socket.
export function useDockerEvents() {
  const queryClient = useQueryClient()

  useEffect(() => {
    let socket: WebSocket | undefined
    let burstTimer: ReturnType<typeof setTimeout> | undefined
    let retryTimer: ReturnType<typeof setTimeout> | undefined
    let retryDelay = 1_000
    let stopped = false

    const refresh = () => {
      void queryClient.invalidateQueries({ queryKey: appQueries.all() })
      void queryClient.invalidateQueries({ queryKey: containerQueries.all() })
    }

    const connect = () => {
      const scheme = location.protocol === 'https:' ? 'wss' : 'ws'
      socket = new WebSocket(`${scheme}://${location.host}/api/events`)
      socket.onopen = () => {
        retryDelay = 1_000
        // Events may have been missed while disconnected.
        refresh()
      }
      socket.onmessage = () => {
        clearTimeout(burstTimer)
        burstTimer = setTimeout(refresh, burstDelay)
      }
      socket.onclose = () => {
        if (stopped) return
        retryTimer = setTimeout(connect, retryDelay)
        retryDelay = Math.min(retryDelay * 2, maxRetryDelay)
      }
    }

    connect()
    return () => {
      stopped = true
      clearTimeout(burstTimer)
      clearTimeout(retryTimer)
      socket?.close()
    }
  }, [queryClient])
}

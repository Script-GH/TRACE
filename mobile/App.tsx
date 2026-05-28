import React, { useEffect, useState } from 'react'
import { ActivityIndicator, Alert, StyleSheet, View } from 'react-native'
import AsyncStorage from '@react-native-async-storage/async-storage'
import { AppNavigator } from './src/navigation'
import { issueDevToken } from './src/services/api'

export default function App() {
  const [ready, setReady] = useState(false)

  useEffect(() => {
    bootstrap()
  }, [])

  async function bootstrap() {
    try {
      const existing = await AsyncStorage.getItem('trace_token')
      if (!existing) {
        // In a real app this would be a proper auth flow.
        // For dev: auto-issue a token for a demo user.
        await issueDevToken('demo_user_1', 'demo@trace.fit')
      }
    } catch (err) {
      Alert.alert('Auth error', String(err))
    } finally {
      setReady(true)
    }
  }

  if (!ready) {
    return (
      <View style={styles.splash}>
        <ActivityIndicator size="large" color="#0A84FF" />
      </View>
    )
  }

  return <AppNavigator />
}

const styles = StyleSheet.create({
  splash: {
    flex: 1,
    backgroundColor: '#000',
    alignItems: 'center',
    justifyContent: 'center',
  },
})

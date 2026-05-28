import React from 'react'
import { NavigationContainer } from '@react-navigation/native'
import { createBottomTabNavigator } from '@react-navigation/bottom-tabs'
import { Text } from 'react-native'

import { TodaysWorkoutScreen } from '../screens/TodaysWorkout'
import { LogWorkoutScreen } from '../screens/LogWorkout'
import { CausalGraphScreen } from '../screens/CausalGraph'

const Tab = createBottomTabNavigator()

export function AppNavigator() {
  return (
    <NavigationContainer>
      <Tab.Navigator
        screenOptions={{
          headerShown: false,
          tabBarStyle: {
            backgroundColor: '#1C1C1E',
            borderTopColor: '#2C2C2E',
            borderTopWidth: 1,
            paddingBottom: 4,
          },
          tabBarActiveTintColor: '#0A84FF',
          tabBarInactiveTintColor: '#636366',
        }}
      >
        <Tab.Screen
          name="Today"
          component={TodaysWorkoutScreen}
          options={{ tabBarIcon: ({ color }) => <Text style={{ fontSize: 20, color }}>🏋️</Text> }}
        />
        <Tab.Screen
          name="Log"
          component={LogWorkoutScreen}
          options={{ tabBarIcon: ({ color }) => <Text style={{ fontSize: 20, color }}>✏️</Text> }}
        />
        <Tab.Screen
          name="My Graph"
          component={CausalGraphScreen}
          options={{ tabBarIcon: ({ color }) => <Text style={{ fontSize: 20, color }}>🔬</Text> }}
        />
      </Tab.Navigator>
    </NavigationContainer>
  )
}

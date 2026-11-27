import calendarData from '../../data/calendar.json'
import type { CalendarData, CalendarEvent } from '../types/calendar'
import { dailyForecast, weatherIcon } from '../weather'

export function Week() {
  const data = calendarData as CalendarData

  if (data.error) {
    return (
      <div className="space-y-2 mt-4">
        <div className="text-sm">Error: {data.error}</div>
      </div>
    )
  }

  // Get start of current week (Monday)
  const today = new Date()
  const currentDay = today.getDay()
  const diffToMonday = currentDay === 0 ? -6 : 1 - currentDay
  const monday = new Date(today)
  monday.setDate(today.getDate() + diffToMonday)
  monday.setHours(0, 0, 0, 0)

  // Generate array of 7 days starting from Monday
  const weekDays = Array.from({ length: 7 }, (_, i) => {
    const day = new Date(monday)
    day.setDate(monday.getDate() + i)
    return day
  })

  // Get next week's events (Monday to Sunday of next week)
  const nextMonday = new Date(monday)
  nextMonday.setDate(monday.getDate() + 7)
  const nextSunday = new Date(nextMonday)
  nextSunday.setDate(nextMonday.getDate() + 6)
  nextSunday.setHours(23, 59, 59, 999)

  // Group events by day
  const eventsByDay = new Map<string, CalendarEvent[]>()
  const nextWeekEvents: CalendarEvent[] = []

  data.events.forEach(event => {
    const eventDate = new Date(event.startDate)
    eventDate.setHours(0, 0, 0, 0)

    // Check if event is next week
    if (eventDate >= nextMonday && eventDate <= nextSunday) {
      nextWeekEvents.push(event)
      return
    }

    // Group by day for current week
    weekDays.forEach(day => {
      const dayKey = day.toISOString().split('T')[0]
      const eventKey = eventDate.toISOString().split('T')[0]
      if (dayKey === eventKey) {
        if (!eventsByDay.has(dayKey)) {
          eventsByDay.set(dayKey, [])
        }
        eventsByDay.get(dayKey)!.push(event)
      }
    })
  })

  const formatTime = (dateString: string) => {
    const date = new Date(dateString)
    return date.toLocaleString('de-DE', {
      hour: '2-digit',
      minute: '2-digit',
    })
  }

  const isToday = (day: Date) => {
    return day.toDateString() === today.toDateString()
  }

  const renderDayCell = (day: Date, index: number) => {
    const dayKey = day.toISOString().split('T')[0]
    const events = eventsByDay.get(dayKey) || []
    // sv-SE formats as YYYY-MM-DD in local time, matching the forecast dates
    const forecast = dailyForecast(day.toLocaleDateString('sv-SE'))
    const ForecastIcon = forecast && weatherIcon(forecast.weatherCode)

    const today = isToday(day)

    return (
      <div key={index}>
        <div
          className={`flex items-center justify-between px-1.5 py-1 ${today ? 'bg-black text-white' : ''}`}
        >
          <span className="font-bold text-lg">
            {day.toLocaleDateString('en-US', { weekday: 'short', day: 'numeric' })}
          </span>
          {forecast && ForecastIcon && (
            <span className="flex items-center gap-1 text-xs tabular-nums">
              <ForecastIcon className="w-4 h-4" />
              {Math.round(forecast.temperatureMin)}–{Math.round(forecast.temperatureMax)}°
            </span>
          )}
        </div>
        <div className="px-1.5 pb-1.5">
          {events.length === 0 ? (
            <div className="text-gray-400 text-md" />
          ) : (
            events.map(event => (
              <div key={event.id} className="text-sm">
                {!event.isAllDay && (
                  <span className="text-xs mr-1 tabular-nums">
                    {formatTime(event.startDate)}
                  </span>
                )}
                <span className="font-medium">{event.title}</span>
              </div>
            ))
          )}
        </div>
      </div>
    )
  }

  const renderNextWeekCell = () => {
    return (
      <div className="px-1.5 py-1">
        <div className="font-bold text-lg mb-1">Next Week</div>
        {nextWeekEvents.length === 0 ? (
          <div className="text-gray-400 text-sm">—</div>
        ) : (
          <div className="columns-2 gap-x-4">
            {nextWeekEvents.map(event => (
              <div key={event.id} className="text-sm font-medium mb-1 break-inside-avoid">
                <span className="text-xs mr-1">
                  {new Date(event.startDate).toLocaleDateString('en-US', { weekday: 'short' })}
                </span>
                {event.title}
              </div>
            ))}
          </div>
        )}
      </div>
    )
  }

  return (
    // Weekdays on top; Saturday, Sunday and next week below. The gaps show the
    // grey background as grid lines.
    <div className="h-full w-full py-2 pl-1">
      <div className="h-full grid grid-cols-5 grid-rows-[auto_auto] gap-px bg-gray-400 border-b border-gray-400">
        {weekDays.map((day, index) => (
          <div
            key={index}
            className={isToday(day) ? 'bg-white border-2 border-black' : 'bg-white'}
          >
            {renderDayCell(day, index)}
          </div>
        ))}
        <div className="bg-white col-span-3">
          {renderNextWeekCell()}
        </div>
      </div>
    </div>
  )
}

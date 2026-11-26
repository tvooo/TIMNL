import energyData from '../../data/energy.json';
import type { EnergyData } from '../types/energy';

const data = energyData as EnergyData;

// Home Assistant hands back raw sensor floats (gas arrives as 6.11999511719)
function formatUsage(value: number): string {
  const magnitude = Math.abs(value);
  return value.toFixed(magnitude >= 100 ? 0 : magnitude >= 10 ? 1 : 2);
}

const euros = new Intl.NumberFormat('de-DE', { style: 'currency', currency: 'EUR' });

export function Energy() {
  if (data.error || data.meters.length === 0) {
    return (
      <div className="flex items-center justify-center h-full">
        <div className="text-center p-8">
          <h2 className="text-xl font-bold mb-2">No energy data</h2>
          <p>{data.error ?? "Run 'npm run fetch-energy' to fetch data"}</p>
        </div>
      </div>
    );
  }

  const costs = data.meters.map(m => m.cost);
  const total = costs.every(c => c !== null) ? costs.reduce((a, c) => a + c!, 0) : null;

  return (
    <div className="h-full w-full flex flex-col py-2 pl-1">
      <div className="flex-1 grid grid-flow-col auto-cols-fr gap-px bg-gray-400">
        {data.meters.map(meter => (
          <div key={meter.label} className="bg-white p-6 flex flex-col">
            <h3 className="text-2xl font-bold">{meter.label}</h3>
            <div className="flex items-baseline gap-2 mt-auto">
              <span className="text-7xl font-bold tabular-nums">{formatUsage(meter.usage)}</span>
              <span className="text-3xl">{meter.unit}</span>
            </div>
            {meter.cost !== null && (
              <div className="text-4xl tabular-nums mt-2">{euros.format(meter.cost)}</div>
            )}
            <div className="text-sm text-gray-400 mt-auto">
              Updated{' '}
              {new Date(meter.lastUpdated).toLocaleTimeString('de-DE', {
                hour: '2-digit',
                minute: '2-digit',
              })}
            </div>
          </div>
        ))}
      </div>
      {total !== null && (
        <div className="border-t border-gray-400 px-6 py-3 flex items-baseline justify-between">
          <span className="text-2xl font-bold">Today</span>
          <span className="text-4xl font-bold tabular-nums">{euros.format(total)}</span>
        </div>
      )}
    </div>
  );
}

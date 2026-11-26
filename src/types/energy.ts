export interface EnergyMeter {
  label: string;
  /** Consumed today. */
  usage: number;
  unit: string;
  /** Cost of today's usage, in euros. */
  cost: number | null;
  lastUpdated: string;
}

export interface EnergyData {
  fetchedAt: string;
  meters: EnergyMeter[];
  error?: string;
}

import { DevConsole } from "./devconsole/DevConsole";
import { StartupHost } from "./StartupHost";

export default function App() {
  return (
    <div className="app">
      <StartupHost />
      <DevConsole />
    </div>
  );
}

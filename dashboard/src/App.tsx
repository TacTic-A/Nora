import "react-datepicker/dist/react-datepicker.css";
import { useTranslation } from "react-i18next";
import { RouterProvider } from "react-router-dom";
import { Direction } from "radix-ui";
import { router } from "./pages/Router";

function App() {
	const { i18n } = useTranslation();
	return (
		<Direction.DirectionProvider dir={i18n.dir(i18n.language)}>
			<RouterProvider router={router} useTransitions={false} />
		</Direction.DirectionProvider>
	);
}

export default App;
